package shop

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/buybackdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// buyback is the SHOP_BUYBACK transaction body (24 §8.2, NS-08, NS-09):
// within the entry's absolute expiry, at the original proceeds, the same
// instance comes back from the escrow to the lowest free bag slot — its ID,
// source, binding, affixes and ledger history untouched — and the debit
// reverses the sale credit. A full bag or a short wallet refuses it without
// a charge; the entry stays available.
func (h handler) buyback(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetShopBuyback()
	id, err := strconv.ParseInt(b.GetBuybackEntryId(), 10, 64)
	if err != nil || id <= 0 {
		return invalid()
	}
	e, found, err := buybackdb.LockEntry(ctx, w.Tx, w.Cmd.Actor, id)
	switch {
	case err != nil:
		return tx.Outcome{}, err
	case !found:
		return reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	case !e.Live(w.Now):
		return reject(pb.ErrorCode_ERROR_CODE_SHOP_BUYBACK_EXPIRED)
	case b.GetExpectedPrice() != econ.BuybackPrice(e.Price) || (b.GetCurrencyId() != "" && b.GetCurrencyId() != e.Currency):
		return reject(pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED)
	}
	st := itemdb.New(w.Tx)
	bag, ok, err := st.ContainerOf(ctx, w.Cmd.Actor, w.Cmd.Account, bagKind)
	if err != nil || !ok {
		return tx.Outcome{}, errors.Join(fmt.Errorf("shop: bag of %d (found %v)", w.Cmd.Actor, ok), err)
	}
	items, err := st.ItemsIn(ctx, bag.ID)
	if err != nil {
		return tx.Outcome{}, err
	}
	free := freeSlots(bag.Capacity, items)
	if len(free) == 0 {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_FULL)
	}
	posted, out, err := h.repay(ctx, w, e)
	if out != nil || err != nil {
		return deref(out), err
	}
	return h.restore(ctx, w, st, e, instance.InSlot(instance.LocBag, bag.ID, bagKind, free[0], w.Cmd.Actor), posted)
}

// repay reverses the sale credit (the buyback price is the proceeds); a
// free entry has nothing to reverse.
func (h handler) repay(ctx context.Context, w *tx.Work, e buybackdb.Entry) (*wallet.Posted, *tx.Outcome, error) {
	if e.SaleWalletEntry == 0 {
		return nil, nil, nil
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return nil, nil, fmt.Errorf("shop: test mark of account %d: %w", w.Cmd.Account, err)
	}
	wtx := walletdb.WithTx(w.Tx)
	wl, err := h.d.Ledger.OpenCharacterWallet(ctx, wtx, w.Cmd.Actor, e.Currency)
	if err != nil {
		return nil, nil, err
	}
	if wl.Balance-w.Cmd.Reserved[e.Currency] < e.Price {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT), nil
	}
	orig, err := wtx.Entry(ctx, e.SaleWalletEntry)
	if err != nil {
		return nil, nil, fmt.Errorf("shop: sale entry %d: %w", e.SaleWalletEntry, err)
	}
	p, err := h.d.Ledger.ReverseIn(ctx, wtx, wallet.TestMarks{wl.ID: test}, wallet.Reversal{EntryID: e.SaleWalletEntry,
		Source: orig.Source, RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, ConfigHash: w.ConfigHash})
	if errors.Is(err, wallet.ErrInsufficientFunds) {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT), nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("shop: reverse sale entry %d: %w", e.SaleWalletEntry, err)
	}
	return &p, nil, nil
}

// restore moves the instance back, closes the entry and answers.
func (h handler) restore(ctx context.Context, w *tx.Work, st *itemdb.Store, e buybackdb.Entry, to instance.Place,
	posted *wallet.Posted) (tx.Outcome, error) {
	op := &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, BusinessType: businessBuyback,
		BusinessID: w.Cmd.RequestID, ConfigHash: w.ConfigHash, Character: w.Cmd.Actor, Account: w.Cmd.Account,
		Now: w.Now, IDs: w.IDs}
	got, err := st.Lock(ctx, e.Item)
	if err != nil {
		return failed(err)
	}
	it := got[e.Item]
	if _, err := instance.Move(ctx, st, op, e.Item, it.Version, to); err != nil {
		return failed(err)
	}
	if err := buybackdb.Close(ctx, w.Tx, e.ID, buybackdb.StateBoughtBack, buybackdb.ReasonBoughtBack, w.Cmd.RequestID,
		w.Now); err != nil {
		return tx.Outcome{}, err
	}
	views, err := saleViews(ctx, w, h.d.Buyback())
	if err != nil {
		return tx.Outcome{}, err
	}
	for _, ev := range op.Events() {
		w.Emit(ev)
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("shop: test mark of account %d: %w", w.Cmd.Account, err)
	}
	out := tx.Success(views, &pb.RewardGrant{RefId: it.TemplateID, Amount: it.Amount, Bound: it.Binding != instance.Unbound,
		IconAssetId: h.d.Catalog().Icon(it.TemplateID), NameKey: h.d.Catalog().NameKey(it.TemplateID)})
	if posted != nil {
		w.AfterCommit(func() { h.d.Ledger.Announce([]wallet.Posted{*posted}) })
		out.Costs = h.d.Ledger.Grants([]wallet.Posted{*posted})
		out.WalletEntries = wallet.EntryViews([]wallet.Posted{*posted})
	}
	w.Emit(buybackEvent(w, e, test))
	return out, nil
}

// buybackEvent is npc.store.buyback.completed (06_data/03 §6:
// original_sale_id、instance、price、expiry), with the configured npc_id and
// the entity as the sale event has them (ISS-306⑤).
func buybackEvent(w *tx.Work, e buybackdb.Entry, test bool) telemetry.Event {
	return telemetry.Event{Name: EventBuybackCompleted, Class: telemetry.ClassBusiness, Character: w.Cmd.Actor,
		RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, TestMarked: test, Fields: []telemetry.Field{
			telemetry.Int("original_sale_id", e.ID), telemetry.String("npc", w.Cmd.NPC),
			telemetry.Int("npc_entity", int64(w.Cmd.Body.GetShopBuyback().GetNpcEntityId())),
			telemetry.Int("instance", e.Item), telemetry.Int("price", e.Price),
			telemetry.String("currency", e.Currency), telemetry.Int("expiry", e.ExpiresAt.UnixMilli()),
			telemetry.String("request_id", w.Cmd.RequestID)}}
}
