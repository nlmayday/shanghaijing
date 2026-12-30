package gmgrant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// questContainer is item_templates.container of quest items: they live in
// the quest bag and come only from quests, never from a grant.
const questContainer = "QUEST"

// grantCtx is one grant inside the executor's transaction.
type grantCtx struct {
	w    *tx.Work
	st   *itemdb.Store
	op   *instance.Op
	root string // the grant's generating root event "test:<ref>"
	// P2-D09: the wallet entries, the grant lines of currencies and
	// cultivation and the realm events.
	posted     []wallet.Posted
	lines      []*pb.RewardGrant
	others     []telemetry.Event
	ledger     *wallet.Ledger
}

func newGrantCtx(w *tx.Work) *grantCtx {
	root := "test:" + strings.TrimPrefix(w.RootEventID, "cmd:")
	return &grantCtx{w: w, st: itemdb.New(w.Tx), root: root, op: &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: root,
		BusinessType: tx.OperationName(w.Cmd.Operation), BusinessID: w.Cmd.RequestID, ConfigHash: w.ConfigHash,
		Character: w.Cmd.Actor, Account: w.Cmd.Account, Now: w.Now, IDs: w.IDs}}
}

func (h handler) run(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	req, ok := w.Cmd.Payload.(*pb.GrantTestItemsRequest)
	if !ok || empty(req) {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("gmgrant: test mark of account %d: %w", w.Cmd.Account, err)
	}
	if !test {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT), nil
	}
	if out := h.checkMoney(req); out != nil {
		return *out, nil
	}
	c := newGrantCtx(w)
	bag, ok, err := c.st.ContainerOf(ctx, w.Cmd.Actor, w.Cmd.Account, bagContainer)
	if err != nil {
		return tx.Outcome{}, err
	}
	if !ok {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND), nil
	}
	pieces, grants, out, err := h.plan(req, w, bag.Capacity)
	if out != nil || err != nil {
		return deref(out), err
	}
	occupied, err := c.occupied(ctx, bag.ID)
	if err != nil {
		return tx.Outcome{}, err
	}
	slots, code := assignSlots(pieces, bag.Capacity, occupied)
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return tx.Reject(code), nil
	}
	for i, p := range pieces {
		if err := c.create(ctx, p, bag.ID, slots[i]); err != nil {
			return fail(err)
		}
	}
	if out, err := c.money(ctx, h.d, req); out != nil || err != nil {
		return deref(out), err
	}
	return c.done(ctx, append(grants, c.lines...))
}

// empty reports a grant that gives nothing.
func empty(req *pb.GrantTestItemsRequest) bool {
	return len(req.GetStacks())+len(req.GetEquipment())+len(req.GetCurrencies()) == 0 && req.GetCultivation() == 0
}

func deref(o *tx.Outcome) tx.Outcome {
	if o == nil {
		return tx.Outcome{}
	}
	return *o
}

// plan turns the request into pieces and the grant lines shown to the
// player; out is the refusal when a spec is not allowed, err an internal
// failure.
func (h handler) plan(req *pb.GrantTestItemsRequest, w *tx.Work, capacity int) ([]piece, []*pb.RewardGrant, *tx.Outcome, error) {
	var pieces []piece
	var grants []*pb.RewardGrant
	for _, s := range req.GetStacks() {
		ps, g, out := h.planStack(s, capacity-len(pieces))
		if out != nil {
			return nil, nil, out, nil
		}
		pieces, grants = append(pieces, ps...), append(grants, g)
	}
	if len(req.GetEquipment()) > 0 && h.d.Item == nil {
		out := tx.FailFinal(pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
		return nil, nil, &out, nil
	}
	for _, e := range req.GetEquipment() {
		if h.d.Templates.DropOnly(e.GetQualityId()) || h.d.Templates.Soul(e.GetTemplateId()) {
			// Natural-drop-only qualities are never granted, test assets
			// included (总指挥 2026-12-08; item/qualities natural_source_rule).
			out := tx.Reject(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE)
			return nil, nil, &out, nil
		}
		eq, ref, err := generateEquipment(*h.d.Item, e, w.IDs.Next().Uint64(), w.Cmd.Actor)
		if err != nil {
			return nil, nil, nil, err
		}
		if ref != nil {
			out := tx.Reject(ref.code)
			return nil, nil, &out, nil
		}
		pieces = append(pieces, piece{kind: instance.KindEquipment, template: e.GetTemplateId(), amount: 1,
			bound: e.GetBound(), slot: slotOf(e.Slot), eq: eq})
		grants = append(grants, &pb.RewardGrant{NameKey: h.d.Templates.EquipmentNameKey(e.GetTemplateId()), Amount: 1,
			Bound: e.GetBound(), RefId: e.GetTemplateId(), IconAssetId: h.d.Templates.EquipmentIcon(e.GetTemplateId())})
	}
	return pieces, grants, nil, nil
}

func (h handler) planStack(s *pb.GrantStackSpec, room int) ([]piece, *pb.RewardGrant, *tx.Outcome) {
	tpl, ok := h.d.Templates.Stack(s.GetTemplateId())
	var code pb.ErrorCode
	switch {
	case h.d.Templates.Soul(s.GetTemplateId()):
		// Souls come only from wild drops (P2-D09 red line ②).
		code = pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE
	case !ok:
		code = pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN
	case tpl.Container == questContainer || s.GetAmount() <= 0:
		code = pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	}
	bound := s.GetBound() || tpl.Bound
	var ps []piece
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		ps, code = stackPiles(s.GetTemplateId(), s.GetAmount(), tpl.Limit, bound, slotOf(s.Slot), max(room, 0))
	}
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		out := tx.Reject(code)
		return nil, nil, &out
	}
	return ps, &pb.RewardGrant{NameKey: tpl.NameKey, Amount: s.GetAmount(), Bound: bound, RefId: s.GetTemplateId(),
		IconAssetId: tpl.IconAssetID}, nil
}

func slotOf(s *uint32) int {
	if s == nil {
		return autoSlot
	}
	return int(*s)
}

// occupied reads the bag's taken slots inside the transaction; the
// character lock keeps them so until the commit.
func (c *grantCtx) occupied(ctx context.Context, bagID int64) (map[int]bool, error) {
	items, err := c.st.ItemsIn(ctx, bagID)
	if err != nil {
		return nil, fmt.Errorf("gmgrant: bag %d: %w", bagID, err)
	}
	out := make(map[int]bool, len(items))
	for _, it := range items {
		if it.Place.Slot != instance.NoSlot {
			out[it.Place.Slot] = true
		}
	}
	return out, nil
}

// create writes one test-marked instance at its slot (CREATED ledger row and
// asset.instance.created by the primitive).
func (c *grantCtx) create(ctx context.Context, p piece, bagID int64, slot int) error {
	actor := c.w.Cmd.Actor
	it := instance.Item{ID: int64(c.w.IDs.Next()), Kind: p.kind, TemplateID: p.template, Amount: p.amount,
		Binding: instance.Unbound, Source: instance.Source{Class: sourceClass, EventID: c.root}, RootEventID: c.root,
		Place: instance.InSlot(instance.LocBag, bagID, bagContainer, slot, actor)}
	if p.bound {
		it.Binding, it.BoundOwnerID = instance.BoundToCharacter, actor
	}
	if _, err := instance.Create(ctx, c.st, c.op, it, p.eq); err != nil {
		return fmt.Errorf("gmgrant: create %s at slot %d: %w", p.template, slot, err)
	}
	return nil
}

// done answers SUCCESS with the bag view and queues the primitives' events
// for after the commit.
func (c *grantCtx) done(ctx context.Context, grants []*pb.RewardGrant) (tx.Outcome, error) {
	v, err := assetview.Containers(ctx, c.w.Tx, c.w.Cmd.Actor, c.w.Cmd.Account, []pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG})
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("gmgrant: views: %w", err)
	}
	if len(c.posted) > 0 {
		wv, err := assetview.Wallets(ctx, c.w.Tx, c.w.Cmd.Actor, c.w.Cmd.Account)
		if err != nil {
			return tx.Outcome{}, fmt.Errorf("gmgrant: wallet views: %w", err)
		}
		v.Wallets = wv.GetWallets()
		posted, ledger := c.posted, c.ledger
		c.w.AfterCommit(func() { ledger.Announce(posted) })
	}
	for _, ev := range append(c.op.Events(), c.others...) {
		c.w.Emit(ev)
	}
	out := tx.Success(v, grants...)
	out.WalletEntries = wallet.EntryViews(c.posted)
	return out, nil
}

// fail maps a primitive error: an unknown stored location freezes the path
// (TX-014), business errors are REJECTED with their code, anything else is
// an error the executor answers as retryable.
func fail(err error) (tx.Outcome, error) {
	if errors.Is(err, instance.ErrUnknownLocation) {
		return tx.Outcome{}, fmt.Errorf("%w: %w", tx.ErrInvariant, err)
	}
	code := instance.Code(err)
	if code == pb.ErrorCode_ERROR_CODE_INTERNAL {
		return tx.Outcome{}, err
	}
	return tx.Reject(code), nil
}
