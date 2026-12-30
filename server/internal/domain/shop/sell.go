package shop

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/buybackdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// ledgerUnlocked is the item_events type of an unlock (P2-B05): a piece
// unlocked less than the cooldown ago is not sold (15 §6.2).
const ledgerUnlocked = "UNLOCKED"

// sale is one SHOP_SELL inside its transaction.
type sale struct {
	w     *tx.Work
	rules bind.Buyback
	st    *itemdb.Store
	lines []saleLine
	total int64
	test  bool
	// What the committed sale announces and answers.
	posted  []wallet.Posted
	events  []telemetry.Event
	removed []string
}

// sell is the SHOP_SELL transaction body (05_technology/02 §8): every
// piece judged and priced, the client's total checked, then per piece the
// entry written, the instance moved to NPC_BUYBACK_ESCROW and the proceeds
// credited; then the oldest live entries over the cap evicted
// (DEC-2026-155). One transaction: all or nothing.
func (h handler) sell(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	ids, ok := saleTargets(w)
	s := &sale{w: w, rules: h.d.Buyback(), st: itemdb.New(w.Tx)}
	// ISS-306⑥: one sale holds at most the buyback cap; the client sells
	// in batches.
	if !ok || len(ids) > s.rules.Cap {
		return invalid()
	}
	// The seller's test mark, read once in this transaction (ISS-407): it
	// decides whether test-marked pieces sell and marks the postings.
	var err error
	if s.test, err = s.st.OwnerIsTest(ctx, instance.Place{OwnerChar: w.Cmd.Actor}); err != nil {
		return tx.Outcome{}, fmt.Errorf("shop: test mark of character %d: %w", w.Cmd.Actor, err)
	}
	if out, err := h.judgeSale(ctx, s, ids); out != nil || err != nil {
		return deref(out), err
	}
	if out, err := confirmEviction(ctx, s); out != nil || err != nil {
		return deref(out), err
	}
	if w.Cmd.Body.GetShopSell().GetExpectedTotal() != s.total {
		return reject(pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED)
	}
	return h.commitSale(ctx, s)
}

// saleTargets reads the body's pieces: each listed once in target_ids,
// amount 0 or 1 (equipment is one piece; ItemAmount).
func saleTargets(w *tx.Work) ([]int64, bool) {
	items := w.Cmd.Body.GetShopSell().GetItems()
	ids := make([]int64, 0, len(items))
	for _, ia := range items {
		id, err := strconv.ParseInt(ia.GetItemId(), 10, 64)
		if err != nil || id <= 0 || ia.GetAmount() < 0 || ia.GetAmount() > 1 || slices.Contains(ids, id) ||
			!slices.Contains(w.Cmd.TargetIDs, id) {
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, len(ids) > 0 && len(ids) == len(w.Cmd.TargetIDs)
}

// judgeSale locks the pieces and refuses the whole sale when any is not
// the character's, not taken, or unlocked within the cooldown.
func (h handler) judgeSale(ctx context.Context, s *sale, ids []int64) (*tx.Outcome, error) {
	w := s.w
	got, err := s.st.Lock(ctx, ids...)
	if err != nil {
		out, err := failed(err)
		return &out, err
	}
	items := make([]instance.Item, len(ids))
	for i, id := range ids {
		it, ok := got[id]
		if !ok || (it.Place.OwnerChar != w.Cmd.Actor && it.Place.OwnerAccount != w.Cmd.Account) {
			return refusal(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND), nil
		}
		items[i] = it
	}
	facts, err := buybackdb.SaleFacts(ctx, w.Tx, ids)
	if err != nil {
		return nil, err
	}
	if s.lines, s.total, err = judge(items, facts, w.Cmd.Actor, s.test, s.rules); err != nil {
		return nil, err
	}
	for _, l := range s.lines {
		if l.block != pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED {
			return refusal(blockCode(l.block)), nil
		}
		at, found, err := s.st.LastEventAt(ctx, l.it.ID, ledgerUnlocked)
		if err != nil {
			return nil, err
		}
		if found && w.Now.Sub(at) < s.rules.UnlockCooldown {
			return refusal(pb.ErrorCode_ERROR_CODE_ASSET_UNLOCK_COOLDOWN), nil
		}
	}
	return nil, nil
}

// confirmEviction refuses a sale that would evict more of the oldest live
// buyback entries than the player confirmed (ShopSell.acknowledged_evict_count,
// ISS-306③): eviction destroys the player's assets, so the server needs
// the confirmation. The refusal is BUYBACK_EVICT_UNCONFIRMED with the
// fresh preview; nothing changes.
func confirmEviction(ctx context.Context, s *sale) (*tx.Outcome, error) {
	w := s.w
	live, err := buybackdb.LiveEntries(ctx, w.Tx, w.Cmd.Actor, w.Now, true)
	if err != nil {
		return nil, err
	}
	b := w.Cmd.Body.GetShopSell()
	if evictions(len(live), len(s.lines), s.rules.Cap) <= int(b.GetAcknowledgedEvictCount()) {
		return nil, nil
	}
	out := tx.Reject(pb.ErrorCode_ERROR_CODE_BUYBACK_EVICT_UNCONFIRMED)
	out.SellPreview = previewOf(b.GetItems(), s.lines, s.total, len(live), s.rules, w.ConfigHash)
	return &out, nil
}

func (s *sale) op(business string) *instance.Op {
	w := s.w
	return &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, BusinessType: business,
		BusinessID: w.Cmd.RequestID, ConfigHash: w.ConfigHash, Character: w.Cmd.Actor, Account: w.Cmd.Account,
		Now: w.Now, IDs: w.IDs}
}

// commitSale writes the entries, moves the pieces, credits the proceeds and
// evicts over the cap.
func (h handler) commitSale(ctx context.Context, s *sale) (tx.Outcome, error) {
	w := s.w
	seq, err := buybackdb.NextSeq(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return tx.Outcome{}, err
	}
	op := s.op(businessSell)
	for i, l := range s.lines {
		if out, err := h.escrow(ctx, s, op, l, seq+int64(i)); out != nil || err != nil {
			return deref(out), err
		}
	}
	evicted, evictOp, err := h.evict(ctx, s)
	if err != nil {
		return tx.Outcome{}, err
	}
	views, err := saleViews(ctx, w, s.rules)
	if err != nil {
		return tx.Outcome{}, err
	}
	views.RemovedItemIds = s.removed
	for _, ev := range append(append(op.Events(), evictOp.Events()...), s.events...) {
		w.Emit(ev)
	}
	if len(s.posted) > 0 {
		w.AfterCommit(func() { h.d.Ledger.Announce(s.posted) })
	}
	out := tx.Success(views)
	out.BuybackEvicted = uint32(evicted)
	out.WalletEntries = wallet.EntryViews(s.posted)
	return out, nil
}

// escrow sells one piece: the proceeds credited, the entry written
// (SOLD_TO_NPC → BUYBACK_AVAILABLE in this transaction) and the instance
// moved to NPC_BUYBACK_ESCROW under the entry.
func (h handler) escrow(ctx context.Context, s *sale, op *instance.Op, l saleLine, seq int64) (*tx.Outcome, error) {
	w := s.w
	e := buybackdb.Entry{ID: int64(w.IDs.Next()), Character: w.Cmd.Actor, Item: l.it.ID, Seq: seq,
		Price: l.price, Liability: l.price, Currency: s.rules.Currency, SaleRequestID: w.Cmd.RequestID,
		SoldAt: w.Now, ExpiresAt: w.Now.Add(s.rules.TTL)}
	if l.price > 0 {
		p, err := h.credit(ctx, s, l)
		if err != nil {
			return nil, err
		}
		s.posted, e.SaleWalletEntry = append(s.posted, p), p.Entry.ID
	}
	if err := buybackdb.Insert(ctx, w.Tx, e); err != nil {
		return nil, err
	}
	if _, err := instance.Move(ctx, s.st, op, l.it.ID, l.it.Version,
		instance.AtRef(instance.LocNPCBuybackEscrow, e.ID, w.Cmd.Actor)); err != nil {
		out, err := failed(err)
		return &out, err
	}
	s.removed = append(s.removed, strconv.FormatInt(l.it.ID, 10))
	s.events = append(s.events, saleEvent(s, e))
	return nil, nil
}

// credit pays one piece's proceeds: a SHOP_SELL credit of the class
// VENDOR_SALE carrying the piece's own source class (ISS-306①) — the
// settlement of the liability accrued when it was generated, no new
// output (24 §7.1; 00 §3 note): read apart as 出售变现, or counted into the
// piece's source account.
func (h handler) credit(ctx context.Context, s *sale, l saleLine) (wallet.Posted, error) {
	w := s.w
	wtx := walletdb.WithTx(w.Tx)
	wl, err := h.d.Ledger.OpenCharacterWallet(ctx, wtx, w.Cmd.Actor, s.rules.Currency)
	if err != nil {
		return wallet.Posted{}, err
	}
	ps, err := h.d.Ledger.PostIn(ctx, wtx, wallet.TestMarks{wl.ID: s.test}, wallet.Posting{WalletID: wl.ID,
		Direction: wallet.Credit, Amount: l.price, BusinessType: businessSell, BusinessID: w.Cmd.RequestID,
		Leg: "item:" + strconv.FormatInt(l.it.ID, 10), Counterparty: npcCounterparty(w),
		Source: wallet.SourceVendorSale, Origin: l.it.Source.Class, RequestID: w.Cmd.RequestID,
		RootEventID: w.RootEventID, ConfigHash: w.ConfigHash})
	if err != nil {
		return wallet.Posted{}, fmt.Errorf("shop: credit sale of %d: %w", l.it.ID, err)
	}
	return ps[0], nil
}

func npcCounterparty(w *tx.Work) string {
	return "npc_entity:" + strconv.FormatUint(w.Cmd.Body.GetShopSell().GetNpcEntityId(), 10)
}

// evict closes the oldest live entries over the cap EXPIRED_SALVAGED
// (EVICTED) and destroys their instances (DEC-2026-155; the preview and the
// result tell the player how many, 24 §8.2).
func (h handler) evict(ctx context.Context, s *sale) (int, *instance.Op, error) {
	w := s.w
	op := s.op(businessEvict)
	live, err := buybackdb.LiveEntries(ctx, w.Tx, w.Cmd.Actor, w.Now, true)
	if err != nil {
		return 0, op, err
	}
	n := evictions(len(live), 0, s.rules.Cap)
	for _, e := range live[:n] {
		if err := salvage(ctx, s.st, w.Tx, op, e, buybackdb.ReasonEvicted); err != nil {
			return 0, op, err
		}
	}
	return n, op, nil
}

// salvage ends an entry EXPIRED_SALVAGED and only then destroys its
// instance (05_technology/02 §8: 到期后才允许销毁).
func salvage(ctx context.Context, st *itemdb.Store, q buybackdb.Querier, op *instance.Op, e buybackdb.Entry, reason string) error {
	if err := buybackdb.Close(ctx, q, e.ID, buybackdb.StateSalvaged, reason, "", op.Now); err != nil {
		return err
	}
	got, err := st.Lock(ctx, e.Item)
	if err != nil {
		return fmt.Errorf("shop: lock salvaged %d: %w", e.Item, err)
	}
	if _, err := instance.Destroy(ctx, st, op, e.Item, got[e.Item].Version, instance.LocDestroyed); err != nil {
		return fmt.Errorf("shop: salvage entry %d: %w", e.ID, err)
	}
	return nil
}

// saleEvent is npc.store.sale.completed for one piece (06_data/03 §6:
// sale_id、npc、instance、price、liability_settled、buyback_expires_at). npc
// is the configured npc_id the map loop resolved, the runtime entity ID is
// npc_entity (ISS-306⑤).
func saleEvent(s *sale, e buybackdb.Entry) telemetry.Event {
	w := s.w
	return telemetry.Event{Name: EventSaleCompleted, Class: telemetry.ClassBusiness, Character: w.Cmd.Actor,
		RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, TestMarked: s.test, Fields: []telemetry.Field{
			telemetry.Int("sale_id", e.ID), telemetry.String("npc", w.Cmd.NPC),
			telemetry.Int("npc_entity", int64(w.Cmd.Body.GetShopSell().GetNpcEntityId())),
			telemetry.Int("instance", e.Item), telemetry.Int("price", e.Price), telemetry.String("currency", e.Currency),
			telemetry.Int("liability_settled", e.Liability), telemetry.Int("buyback_expires_at", e.ExpiresAt.UnixMilli()),
			telemetry.String("request_id", w.Cmd.RequestID)}}
}

// saleViews is the bag, the wallets and the buyback list after a change.
func saleViews(ctx context.Context, w *tx.Work, rules bind.Buyback) (*pb.AssetViewSync, error) {
	v, err := resultViews(ctx, w)
	if err != nil {
		return nil, err
	}
	live, err := buybackdb.LiveEntries(ctx, w.Tx, w.Cmd.Actor, w.Now, false)
	if err != nil {
		return nil, err
	}
	v.Buyback = buybackList(live, rules)
	free, balances := viewRoom(v)
	markBuyable(v.Buyback, free, balances)
	return v, nil
}
