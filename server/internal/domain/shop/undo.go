package shop

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/shopdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
)

// undoBlock is why an order cannot be undone at now, UNSPECIFIED when it
// can (24 §8.1): undone already, the window closed, merged into an
// existing stack, or an instance no longer in the character's bag
// unlocked with its delivered amount and an untouched ledger.
func undoBlock(ctx context.Context, q shopdb.Querier, o shopdb.Order, character int64, now time.Time,
	items map[int64]instance.Item) (pb.ErrorCode, error) {
	switch {
	case o.State != shopdb.StateCompleted:
		return pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE, nil
	case !now.Before(o.UndoUntil):
		return pb.ErrorCode_ERROR_CODE_SHOP_UNDO_EXPIRED, nil
	case o.Merged:
		return pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE, nil
	}
	for i, id := range o.ItemIDs {
		it, ok := items[id]
		if !ok || it.Place.Location != instance.LocBag || it.Place.OwnerChar != character || it.Locked ||
			it.Amount != o.ItemAmounts[i] {
			return pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE, nil
		}
		clean, err := shopdb.Untouched(ctx, q, id)
		if err != nil {
			return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, err
		}
		if !clean {
			return pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE, nil
		}
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

// undo is the SHOP_BUY_UNDO transaction body.
func (h handler) undo(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	ref := w.Cmd.Body.GetShopBuyUndo().GetPurchaseRequestId()
	if ref == "" {
		return invalid()
	}
	o, found, err := shopdb.LockOrder(ctx, w.Tx, w.Cmd.Actor, ref)
	if err != nil {
		return tx.Outcome{}, err
	}
	if !found {
		return reject(pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE)
	}
	st := itemdb.New(w.Tx)
	items := map[int64]instance.Item{}
	if len(o.ItemIDs) > 0 && o.State == shopdb.StateCompleted && !o.Merged {
		if items, err = st.Lock(ctx, o.ItemIDs...); err != nil {
			return failed(err)
		}
	}
	code, err := undoBlock(ctx, w.Tx, o, w.Cmd.Actor, w.Now, items)
	if err != nil {
		return tx.Outcome{}, err
	}
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return reject(code)
	}
	// The undo is its own root event (the command's): the delivery's
	// shop:<order> root already numbered the instances' first ledger steps.
	op := &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID,
		BusinessType: businessUndo, BusinessID: w.Cmd.RequestID, ConfigHash: w.ConfigHash, Character: w.Cmd.Actor,
		Account: w.Cmd.Account, Now: w.Now, IDs: w.IDs}
	removed := make([]string, 0, len(o.ItemIDs))
	for _, id := range o.ItemIDs {
		if _, err := instance.Destroy(ctx, st, op, id, items[id].Version, instance.LocDestroyed); err != nil {
			return failed(err)
		}
		removed = append(removed, strconv.FormatInt(id, 10))
	}
	if err := h.giveBack(ctx, w, o); err != nil {
		return tx.Outcome{}, err
	}
	posted, err := h.refund(ctx, w, o, op.RootEventID)
	if err != nil {
		return tx.Outcome{}, err
	}
	if err := shopdb.MarkUndone(ctx, w.Tx, o.ID, w.Cmd.RequestID, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	views, err := resultViews(ctx, w)
	if err != nil {
		return tx.Outcome{}, err
	}
	views.RemovedItemIds = removed
	for _, ev := range op.Events() {
		w.Emit(ev)
	}
	out := tx.Success(views)
	if posted != nil {
		w.AfterCommit(func() { h.d.Ledger.Announce([]wallet.Posted{*posted}) })
		out.Grants = h.d.Ledger.Grants([]wallet.Posted{*posted})
		out.WalletEntries = wallet.EntryViews([]wallet.Posted{*posted})
	}
	out.Costs = h.recalled(o, items)
	return out, nil
}

// recalled is the undo's cost line (P2-B11b): the goods taken back, one
// line for the order's template with the destroyed amount, named by the
// offer (the purchase's grant line).
func (h handler) recalled(o shopdb.Order, items map[int64]instance.Item) []*pb.RewardGrant {
	var g *pb.RewardGrant
	for _, id := range o.ItemIDs {
		it := items[id]
		if g == nil {
			g = &pb.RewardGrant{RefId: it.TemplateID, Bound: it.Binding != instance.Unbound,
				IconAssetId: h.d.Catalog().Icon(it.TemplateID)}
			if off, ok := h.d.Catalog().Offer(o.OfferID); ok {
				g.NameKey = off.NameKey
			}
		}
		g.Amount += it.Amount
	}
	if g == nil {
		return nil
	}
	return []*pb.RewardGrant{g}
}

// giveBack returns the order's quantity to the counters of its period:
// the character's or account's limit and the stock, whichever exist.
func (h handler) giveBack(ctx context.Context, w *tx.Work, o shopdb.Order) error {
	keys := []shopdb.Key{
		{Scope: shopdb.ScopeCharacter, Owner: w.Cmd.Actor, Offer: o.OfferID, PeriodStart: o.PeriodStart},
		{Scope: shopdb.ScopeAccount, Owner: w.Cmd.Account, Offer: o.OfferID, PeriodStart: o.PeriodStart},
		{Scope: shopdb.ScopeStock, Offer: o.OfferID, PeriodStart: o.PeriodStart},
	}
	for _, k := range keys {
		n, ok, err := shopdb.LockExisting(ctx, w.Tx, k)
		if err != nil {
			return err
		}
		if ok && n > 0 {
			if err := shopdb.AddCounter(ctx, w.Tx, k, -min(n, o.Quantity), w.Now); err != nil {
				return err
			}
		}
	}
	return nil
}

// refund reverses the purchase debit with a paired entry (ISS-300①): the
// same class and subclass (SINK / NPC_SHOP), reverses_entry_id naming the
// original debit (whose request_id is the purchase's), the undo command's
// own request_id; no new output, no STORE source.
func (h handler) refund(ctx context.Context, w *tx.Work, o shopdb.Order, root string) (*wallet.Posted, error) {
	if o.WalletEntryID == 0 {
		return nil, nil
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return nil, fmt.Errorf("shop: test mark of account %d: %w", w.Cmd.Account, err)
	}
	wtx := walletdb.WithTx(w.Tx)
	wl, err := h.d.Ledger.OpenCharacterWallet(ctx, wtx, w.Cmd.Actor, o.Currency)
	if err != nil {
		return nil, err
	}
	p, err := h.d.Ledger.ReverseIn(ctx, wtx, wallet.TestMarks{wl.ID: test}, wallet.Reversal{EntryID: o.WalletEntryID,
		Source: debitSource, RequestID: w.Cmd.RequestID, RootEventID: root, ConfigHash: w.ConfigHash})
	if err != nil {
		return nil, fmt.Errorf("shop: reverse entry %d of order %d: %w", o.WalletEntryID, o.ID, err)
	}
	return &p, nil
}
