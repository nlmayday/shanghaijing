package shop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/shopdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

// ErrUnknownShop: the shop ID is no SHOP service with offers.
var ErrUnknownShop = errors.New("shop: unknown shop")

// Viewer builds the shop view (ShopViewRequest → ShopView, payload 1103;
// UI-SHOP-001, 15 §8, 24 §8.1, §9): every price, limit, stock, reset time,
// quantity cap and undo state is computed here, the client only shows
// them. It reads the database outside any transaction, so the world calls
// it outside every map loop. access is OK and sin_value 0: the world
// overlays red and gray names and the NPC's state. The buyback list
// (P2-B11) is the character's live entries with their escrowed instances.
type Viewer struct {
	d    Deps
	q    shopdb.Querier
	clk  clock.Clock
	hash func() string
}

// NewViewer reads through q (the connection pool).
func NewViewer(d Deps, q shopdb.Querier, clk clock.Clock, hash func() string) (*Viewer, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	if q == nil || clk == nil || hash == nil {
		return nil, errors.New("shop: NewViewer needs a querier, a clock and the config hash")
	}
	return &Viewer{d: d, q: q, clk: clk, hash: hash}, nil
}

// actorState is what the offers' caps read once per view.
type actorState struct {
	character, account int64
	now                time.Time
	balances           map[string]int64
	capacity           int
	items              []instance.Item
	activated          int
}

// View lists a shop's offers for the character, and its purchases still
// within the undo window.
func (v *Viewer) View(ctx context.Context, character, account int64, shopID string) (*pb.ShopView, error) {
	cat := v.d.Catalog()
	sh, ok := cat.Shop(shopID)
	if !ok || len(sh.Offers) == 0 {
		return nil, fmt.Errorf("%w: %q", ErrUnknownShop, shopID)
	}
	a, err := v.state(ctx, cat, sh, character, account)
	if err != nil {
		return nil, err
	}
	out := &pb.ShopView{ShopId: shopID, Access: pb.ShopAccess_SHOP_ACCESS_OK, ConfigHash: v.hash(),
		Buyback: &pb.BuybackView{}}
	for _, o := range cat.Offers(shopID) {
		so, err := v.offer(ctx, sh, o, a)
		if err != nil {
			return nil, err
		}
		out.Offers = append(out.Offers, so)
	}
	if out.RecentPurchases, err = v.recent(ctx, a, shopID); err != nil {
		return nil, err
	}
	if err := v.buyback(ctx, a, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (v *Viewer) state(ctx context.Context, cat Catalog, sh bind.Shop, character, account int64) (actorState, error) {
	a := actorState{character: character, account: account, now: v.clk.Now(), balances: map[string]int64{}}
	wv, err := assetview.Wallets(ctx, v.q, character, account)
	if err != nil {
		return a, err
	}
	for _, w := range wv.GetWallets() {
		a.balances[w.GetCurrencyId()] = w.GetBalance()
	}
	st := itemdb.New(v.q)
	bag, ok, err := st.ContainerOf(ctx, character, account, bagKind)
	if err != nil {
		return a, err
	}
	if ok {
		a.capacity = bag.Capacity
		if a.items, err = st.ItemsIn(ctx, bag.ID); err != nil {
			return a, err
		}
	}
	if sh.ByLandmarks() {
		a.activated, err = activatedTier(ctx, v.q, cat, character)
	}
	return a, err
}

// offer is one ShopOffer with its caps: the tightest of the limit left,
// the stock left, the balance and the bag decides max_quantity.
func (v *Viewer) offer(ctx context.Context, sh bind.Shop, o bind.ShopOffer, a actorState) (*pb.ShopOffer, error) {
	unit, err := econ.ShopUnitPrice(o.BaseCost, o.Radicand)
	if err != nil {
		return nil, fmt.Errorf("shop: offer %s: %w", o.ID, err)
	}
	start, reset := period(v.d.Calendar, o.Reset, a.now)
	so := &pb.ShopOffer{OfferId: o.ID, OfferVersion: uint32(o.Version), TemplateId: o.TemplateID, NameKey: o.NameKey,
		IconAssetId: o.IconAssetID, Binding: pb.Binding_BINDING_UNBOUND, UnitPrice: unit, CurrencyId: o.Currency, Stackable: true,
		MaxStack: uint32(o.StackLimit), LimitPeriod: limitPeriod(o), Destination: pb.PurchaseDestination_PURCHASE_DESTINATION_BAG,
		MergesIntoStack: mergeRoom(o, a.character, a.items) > 0}
	if o.Bound {
		so.Binding = pb.Binding_BINDING_CHARACTER
	}
	so.SellBackAllowed, so.SellBackPrice = sellBack(o, so.Stackable)
	if reset != nil {
		so.ResetAtUnixMs = reset.UnixMilli()
	}
	caps, err := v.caps(ctx, o, a, start, unit, so)
	if err != nil {
		return nil, err
	}
	so.MaxQuantity, so.MaxQuantityReason = tightest(caps)
	so.Available = so.MaxQuantity > 0 && tierOpen(sh, o, a.activated)
	if !so.Available {
		so.UnavailableErrorCode = unavailable(tierOpen(sh, o, a.activated), so.MaxQuantityReason)
	}
	return so, nil
}

type quantityCap struct {
	n      int64
	reason pb.QuantityCapReason
}

func (v *Viewer) caps(ctx context.Context, o bind.ShopOffer, a actorState, start time.Time, unit int64,
	so *pb.ShopOffer) ([]quantityCap, error) {
	var caps []quantityCap
	if o.HasLimit {
		n, err := shopdb.ReadCounter(ctx, v.q, limitKey(o, a.character, a.account, start))
		if err != nil {
			return nil, err
		}
		limit := uint32(o.Limit)
		so.PurchaseLimit, so.Purchased = &limit, uint32(n)
		so.LimitScope = pb.LimitScope_LIMIT_SCOPE_CHARACTER
		if o.LimitScope == shopdb.ScopeAccount {
			so.LimitScope = pb.LimitScope_LIMIT_SCOPE_ACCOUNT
		}
		caps = append(caps, quantityCap{max(0, o.Limit-n), pb.QuantityCapReason_QUANTITY_CAP_REASON_LIMIT_REMAINING})
	}
	if o.HasStock {
		n, err := shopdb.ReadCounter(ctx, v.q, stockKey(o, start))
		if err != nil {
			return nil, err
		}
		left := uint32(max(0, o.Stock-n))
		so.Stock = &left
		caps = append(caps, quantityCap{int64(left), pb.QuantityCapReason_QUANTITY_CAP_REASON_STOCK})
	}
	if unit > 0 {
		caps = append(caps, quantityCap{a.balances[o.Currency] / unit, pb.QuantityCapReason_QUANTITY_CAP_REASON_WALLET})
	}
	caps = append(caps, quantityCap{bagRoom(o, a.character, a.capacity, a.items), pb.QuantityCapReason_QUANTITY_CAP_REASON_BAG_SPACE})
	return caps, nil
}

// tightest picks the smallest cap, the first listed on a tie.
func tightest(caps []quantityCap) (uint32, pb.QuantityCapReason) {
	best := caps[0]
	for _, c := range caps[1:] {
		if c.n < best.n {
			best = c
		}
	}
	return uint32(max(0, best.n)), best.reason
}

func unavailable(tierOK bool, reason pb.QuantityCapReason) pb.ErrorCode {
	switch {
	case !tierOK:
		return pb.ErrorCode_ERROR_CODE_SHOP_OFFER_NOT_FOUND
	case reason == pb.QuantityCapReason_QUANTITY_CAP_REASON_WALLET:
		return pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT
	case reason == pb.QuantityCapReason_QUANTITY_CAP_REASON_BAG_SPACE:
		return pb.ErrorCode_ERROR_CODE_BAG_FULL
	case reason == pb.QuantityCapReason_QUANTITY_CAP_REASON_STOCK:
		return pb.ErrorCode_ERROR_CODE_SHOP_STOCK_EXHAUSTED
	}
	return pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED
}

// recent lists the purchases in this shop whose undo window is open.
func (v *Viewer) recent(ctx context.Context, a actorState, shopID string) ([]*pb.ShopPurchaseRecord, error) {
	orders, err := shopdb.RecentOrders(ctx, v.q, a.character, shopID, a.now)
	if err != nil {
		return nil, err
	}
	items := make(map[int64]instance.Item, len(a.items))
	for _, it := range a.items {
		items[it.ID] = it
	}
	out := make([]*pb.ShopPurchaseRecord, 0, len(orders))
	for _, o := range orders {
		code, err := undoBlock(ctx, v.q, o, a.character, a.now, items)
		if err != nil {
			return nil, err
		}
		out = append(out, &pb.ShopPurchaseRecord{PurchaseRequestId: o.RequestID, OfferId: o.OfferID, Quantity: o.Quantity,
			TotalPrice: o.TotalPrice, CurrencyId: o.Currency, PurchasedAtUnixMs: o.CommittedAt.UnixMilli(),
			UndoUntilUnixMs: o.UndoUntil.UnixMilli(), Undoable: code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED,
			UndoBlockErrorCode: code})
	}
	return out, nil
}
