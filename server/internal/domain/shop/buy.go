package shop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/shopdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// The purchase debit is a consumption: class SINK, its own subclass
// NPC_SHOP, apart from the service fees (ISS-300①).
const (
	debitSource   = wallet.SourceSink
	debitSubclass = wallet.SinkNPCShop
)

// purchase is one SHOP_BUY inside its transaction.
type purchase struct {
	w      *tx.Work
	shop   bind.Shop
	offer  bind.ShopOffer
	qty    int64
	unit   int64
	total  int64
	start  time.Time
	reset  *time.Time
	order  int64
	before int64 // limit counter before the purchase
}

// buy is the SHOP_BUY transaction body.
func (h handler) buy(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	p, out, err := h.check(ctx, w)
	if out != nil || err != nil {
		return deref(out), err
	}
	if out, err := h.count(ctx, p); out != nil || err != nil {
		return deref(out), err
	}
	st := itemdb.New(w.Tx)
	bag, ok, err := st.ContainerOf(ctx, w.Cmd.Actor, w.Cmd.Account, bagKind)
	if err != nil || !ok {
		return tx.Outcome{}, errors.Join(fmt.Errorf("shop: bag of %d (found %v)", w.Cmd.Actor, ok), err)
	}
	items, err := st.ItemsIn(ctx, bag.ID)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("shop: bag %d: %w", bag.ID, err)
	}
	place, fits := plan(p.offer, w.Cmd.Actor, bag.Capacity, items, p.qty)
	if !fits {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_FULL)
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("shop: test mark of account %d: %w", w.Cmd.Account, err)
	}
	posted, out, err := h.charge(ctx, p, test)
	if out != nil || err != nil {
		return deref(out), err
	}
	return h.deliver(ctx, p, st, bag.ID, place, posted, test)
}

// check reads the offer and settles everything that needs no lock: the
// shop and offer, the tier on sale, the quantity, the version and price.
func (h handler) check(ctx context.Context, w *tx.Work) (*purchase, *tx.Outcome, error) {
	b := w.Cmd.Body.GetShopBuy()
	cat := h.d.Catalog()
	sh, okShop := cat.Shop(b.GetShopId())
	o, okOffer := cat.Offer(b.GetOfferId())
	if !okShop || !okOffer || o.ShopID != sh.ID {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_SHOP_OFFER_NOT_FOUND), nil
	}
	if b.GetQuantity() <= 0 {
		out := tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
		return nil, &out, nil
	}
	open, err := h.onSale(ctx, w.Tx, w.Cmd.Actor, sh, o)
	if err != nil || !open {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_SHOP_OFFER_NOT_FOUND), err
	}
	if int64(b.GetOfferVersion()) != o.Version {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_SHOP_OFFER_CHANGED), nil
	}
	unit, err := econ.ShopUnitPrice(o.BaseCost, o.Radicand)
	if err != nil {
		return nil, nil, fmt.Errorf("shop: offer %s: %w", o.ID, err)
	}
	total, err := econ.ShopTotal(unit, b.GetQuantity())
	if err != nil {
		out := tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
		return nil, &out, nil
	}
	if b.GetExpectedPrice() != total || b.GetCurrencyId() != o.Currency {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED), nil
	}
	start, reset := period(h.d.Calendar, o.Reset, w.Now)
	return &purchase{w: w, shop: sh, offer: o, qty: b.GetQuantity(), unit: unit, total: total, start: start,
		reset: reset, order: int64(w.IDs.Next())}, nil, nil
}

// onSale applies the tier rule; only an ACTIVATED_LANDMARKS shop reads
// the character's waystones (ISS-300③).
func (h handler) onSale(ctx context.Context, q shopdb.Querier, character int64, sh bind.Shop, o bind.ShopOffer) (bool, error) {
	activated := 0
	if sh.ByLandmarks() && o.ItemTier {
		var err error
		if activated, err = activatedTier(ctx, q, h.d.Catalog(), character); err != nil {
			return false, err
		}
	}
	return tierOpen(sh, o, activated), nil
}

// activatedTier is the highest region tier among the character's
// activated waystones.
func activatedTier(ctx context.Context, q shopdb.Querier, cat Catalog, character int64) (int, error) {
	maps, err := shopdb.ActivatedMaps(ctx, q, character)
	if err != nil {
		return 0, err
	}
	best := 0
	for _, m := range maps {
		best = max(best, cat.MapTier(m))
	}
	return best, nil
}

// count locks the limit and stock counters of the period and refuses a
// purchase over either (24 §9): SHOP_LIMIT_REACHED over the limit,
// SHOP_STOCK_EXHAUSTED over the stock (ISS-300②).
func (h handler) count(ctx context.Context, p *purchase) (*tx.Outcome, error) {
	w, o := p.w, p.offer
	if o.HasLimit {
		n, err := shopdb.LockCounter(ctx, w.Tx, limitKey(o, w.Cmd.Actor, w.Cmd.Account, p.start), p.reset, w.Now)
		if err != nil {
			return nil, err
		}
		if n+p.qty > o.Limit {
			return refusal(pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED), nil
		}
		p.before = n
	}
	if o.HasStock {
		n, err := shopdb.LockCounter(ctx, w.Tx, stockKey(o, p.start), p.reset, w.Now)
		if err != nil {
			return nil, err
		}
		if n+p.qty > o.Stock {
			return refusal(pb.ErrorCode_ERROR_CODE_SHOP_STOCK_EXHAUSTED), nil
		}
	}
	return nil, nil
}

// charge debits the total; out is the refusal when the balance, less the
// other in-flight commands' reservations, is short.
func (h handler) charge(ctx context.Context, p *purchase, test bool) ([]wallet.Posted, *tx.Outcome, error) {
	if p.total == 0 {
		return nil, nil, nil
	}
	w := p.w
	wtx := walletdb.WithTx(w.Tx)
	wl, err := h.d.Ledger.OpenCharacterWallet(ctx, wtx, w.Cmd.Actor, p.offer.Currency)
	if err != nil {
		return nil, nil, err
	}
	if wl.Balance-w.Cmd.Reserved[p.offer.Currency] < p.total {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT), nil
	}
	posted, err := h.d.Ledger.PostIn(ctx, wtx, wallet.TestMarks{wl.ID: test}, wallet.Posting{WalletID: wl.ID,
		Direction: wallet.Debit, Amount: p.total, BusinessType: businessBuy, BusinessID: w.Cmd.RequestID,
		Leg: fmt.Sprintf("char:%d:shop", w.Cmd.Actor), Counterparty: p.offer.ID, Source: debitSource,
		SinkSubclass: debitSubclass, RequestID: w.Cmd.RequestID, RootEventID: p.root(), ConfigHash: w.ConfigHash})
	if errors.Is(err, wallet.ErrInsufficientFunds) {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT), nil
	}
	return posted, nil, err
}

func (p *purchase) root() string { return rootKind + strconv.FormatInt(p.order, 10) }

func (p *purchase) op() *instance.Op {
	w := p.w
	return &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: p.root(), BusinessType: businessBuy,
		BusinessID: w.Cmd.RequestID, ConfigHash: w.ConfigHash, Character: w.Cmd.Actor, Account: w.Cmd.Account,
		Now: w.Now, IDs: w.IDs}
}

// deliver puts the pieces in the bag, adds the counters, writes the order
// and answers with the bag and wallets.
func (h handler) deliver(ctx context.Context, p *purchase, st *itemdb.Store, bagID int64, place placement,
	posted []wallet.Posted, test bool) (tx.Outcome, error) {
	w, o, op := p.w, p.offer, p.op()
	ord := shopdb.Order{ID: p.order, Character: w.Cmd.Actor, RequestID: w.Cmd.RequestID, ShopID: p.shop.ID,
		OfferID: o.ID, OfferVersion: o.Version, UnitPrice: p.unit, Quantity: p.qty, TotalPrice: p.total,
		Currency: o.Currency, UndoUntil: w.Now.Add(p.shop.UndoWindow), ItemIDs: []int64{}, ItemAmounts: []int64{},
		PeriodStart: p.start, CommittedAt: w.Now}
	if len(posted) > 0 {
		ord.WalletEntryID = posted[0].Entry.ID
	}
	if place.into != nil {
		if _, err := instance.MergeIn(ctx, st, op, place.into.ID, place.into.Version, p.qty, o.StackLimit, storeSource); err != nil {
			return failed(err)
		}
		ord.Merged = true
	}
	for i, slot := range place.slots {
		it := newStack(p, int64(w.IDs.Next()), place.amounts[i], bagID, slot)
		if _, err := instance.Create(ctx, st, op, it, nil); err != nil {
			return failed(err)
		}
		ord.ItemIDs, ord.ItemAmounts = append(ord.ItemIDs, it.ID), append(ord.ItemAmounts, it.Amount)
	}
	if err := h.addCounters(ctx, p); err != nil {
		return tx.Outcome{}, err
	}
	if err := shopdb.InsertOrder(ctx, w.Tx, ord); err != nil {
		return tx.Outcome{}, err
	}
	views, err := resultViews(ctx, w)
	if err != nil {
		return tx.Outcome{}, err
	}
	for _, ev := range op.Events() {
		w.Emit(ev)
	}
	w.Emit(purchaseEvent(p, test))
	if len(posted) > 0 {
		w.AfterCommit(func() { h.d.Ledger.Announce(posted) })
	}
	grant := &pb.RewardGrant{NameKey: o.NameKey, Amount: p.qty, Bound: o.Bound, RefId: o.TemplateID,
		IconAssetId: o.IconAssetID}
	out := tx.Success(views, grant)
	out.Costs = h.d.Ledger.Grants(posted)
	out.WalletEntries = wallet.EntryViews(posted)
	return out, nil
}

func newStack(p *purchase, id, amount, bagID int64, slot int) instance.Item {
	it := instance.Item{ID: id, Kind: instance.KindStack, TemplateID: p.offer.TemplateID, Amount: amount,
		Binding: instance.Unbound, Source: instance.Source{Class: storeSource, EventID: p.root()}, RootEventID: p.root(),
		Place: instance.InSlot(instance.LocBag, bagID, bagKind, slot, p.w.Cmd.Actor)}
	if p.offer.Bound {
		it.Binding, it.BoundOwnerID = instance.BoundToCharacter, p.w.Cmd.Actor
	}
	return it
}

func (h handler) addCounters(ctx context.Context, p *purchase) error {
	w, o := p.w, p.offer
	if o.HasLimit {
		if err := shopdb.AddCounter(ctx, w.Tx, limitKey(o, w.Cmd.Actor, w.Cmd.Account, p.start), p.qty, w.Now); err != nil {
			return err
		}
	}
	if o.HasStock {
		return shopdb.AddCounter(ctx, w.Tx, stockKey(o, p.start), p.qty, w.Now)
	}
	return nil
}

// purchaseEvent is the npc.store.purchase.completed of a committed
// purchase (06_data/03 §6: npc、offer、quantity、price、limit_before/after);
// the limit fields are absent for an unlimited offer.
func purchaseEvent(p *purchase, test bool) telemetry.Event {
	w, o := p.w, p.offer
	fields := []telemetry.Field{telemetry.String("npc", p.shop.NPC), telemetry.String("shop_id", p.shop.ID),
		telemetry.String("offer", o.ID), telemetry.Int("offer_version", o.Version), telemetry.Int("quantity", p.qty),
		telemetry.Int("price", p.total), telemetry.String("currency", o.Currency),
		telemetry.Int("order_id", p.order), telemetry.String("request_id", w.Cmd.RequestID)}
	if o.HasLimit {
		fields = append(fields, telemetry.Int("limit_before", p.before), telemetry.Int("limit_after", p.before+p.qty))
	}
	return telemetry.Event{Name: EventPurchaseCompleted, Class: telemetry.ClassBusiness, Character: w.Cmd.Actor,
		RequestID: w.Cmd.RequestID, RootEventID: p.root(), TestMarked: test, Fields: fields}
}

// resultViews is the bag and the wallets after the change.
func resultViews(ctx context.Context, w *tx.Work) (*pb.AssetViewSync, error) {
	v, err := assetview.Containers(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account, []pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG})
	if err != nil {
		return nil, err
	}
	wv, err := assetview.Wallets(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account)
	if err != nil {
		return nil, err
	}
	v.Wallets = wv.GetWallets()
	return v, nil
}

// failed maps a primitive error: business errors are REJECTED with their
// code, an unknown stored location freezes the path, anything else is an
// error the executor answers as retryable.
func failed(err error) (tx.Outcome, error) {
	var ve *instance.VersionError
	switch {
	case errors.As(err, &ve):
		return reject(pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION)
	case errors.Is(err, instance.ErrUnknownLocation):
		return tx.Outcome{}, fmt.Errorf("%w: %w", tx.ErrInvariant, err)
	}
	if code := instance.Code(err); code != pb.ErrorCode_ERROR_CODE_INTERNAL {
		return reject(code)
	}
	return tx.Outcome{}, err
}

func refusal(code pb.ErrorCode) *tx.Outcome {
	out := tx.Reject(code)
	return &out
}

func deref(o *tx.Outcome) tx.Outcome {
	if o == nil {
		return tx.Outcome{}
	}
	return *o
}
