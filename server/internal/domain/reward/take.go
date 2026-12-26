package reward

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/rewarddb"
)

// take is PENDING_CLAIM_TAKE: the named AVAILABLE entries (none named: all
// of them, in order) are claimed whole when all their items fit the bag
// and quest bag; an entry that does not fit stays. Nothing fitting is
// BAG_FULL; a named entry that is not AVAILABLE is ASSET_NOT_FOUND; claim
// all with nothing AVAILABLE is a no-op success (总指挥 2026-12-26). Then
// queued (DELIVERING) entries move up in order while the stash has room.
func (h handler) take(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetPendingClaimTake()
	if b == nil {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	open, err := rewarddb.OpenClaims(ctx, w.Tx, w.Cmd.Actor, true)
	if err != nil {
		return tx.Outcome{}, err
	}
	targets, out := pick(open, b.GetPendingClaimIds())
	if out != nil {
		return *out, nil
	}
	rules := h.d.Rules()
	t := &taker{w: w, rules: rules, st: itemdb.New(w.Tx)}
	t.op = &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, BusinessType: "PENDING_CLAIM_TAKE",
		BusinessID: w.Cmd.RequestID, ConfigHash: w.ConfigHash, Character: w.Cmd.Actor, Account: w.Cmd.Account,
		Now: w.Now, IDs: w.IDs}
	claimed, err := t.claim(ctx, targets)
	if err != nil {
		return failed(err)
	}
	if claimed == 0 && len(targets) > 0 {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL), nil
	}
	if err := promote(ctx, w, rules.Capacity()); err != nil {
		return tx.Outcome{}, err
	}
	for _, ev := range t.op.Events() {
		w.Emit(ev)
	}
	v, err := assetview.Containers(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account,
		[]pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG, pb.ContainerKind_CONTAINER_KIND_QUEST_BAG})
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("reward: views: %w", err)
	}
	if err := pendingInto(ctx, w.Tx, v, w.Cmd.Actor, rules); err != nil {
		return tx.Outcome{}, err
	}
	return tx.Success(v), nil
}

// pick resolves the named entries among the open ones (none named: every
// AVAILABLE entry, in order).
func pick(open []rewarddb.Claim, names []string) ([]rewarddb.Claim, *tx.Outcome) {
	var out []rewarddb.Claim
	if len(names) == 0 {
		for _, c := range open {
			if c.State == rewarddb.ClaimAvailable {
				out = append(out, c)
			}
		}
		return out, nil
	}
	byID := map[int64]rewarddb.Claim{}
	for _, c := range open {
		if c.State == rewarddb.ClaimAvailable {
			byID[c.ID] = c
		}
	}
	seen := map[int64]bool{}
	for _, s := range names {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			o := tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
			return nil, &o
		}
		c, ok := byID[id]
		if !ok {
			o := tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
			return nil, &o
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, c)
		}
	}
	return out, nil
}

type taker struct {
	w     *tx.Work
	rules Rules
	st    *itemdb.Store
	op    *instance.Op
}

// claim moves every entry that fits; it returns how many were claimed.
func (t *taker) claim(ctx context.Context, targets []rewarddb.Claim) (int, error) {
	ids := make([]int64, len(targets))
	for i, c := range targets {
		ids[i] = c.ID
	}
	inEntry, err := rewarddb.ClaimItems(ctx, t.w.Tx, ids)
	if err != nil {
		return 0, err
	}
	sh, err := shelves(ctx, t.st, t.w.Cmd.Actor, t.w.Cmd.Account)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range targets {
		ps, err := t.pieces(ctx, inEntry[c.ID])
		if err != nil {
			return 0, err
		}
		if !fits(sh, ps, t.w.Cmd.Actor) {
			continue
		}
		if err := t.move(ctx, sh, ps); err != nil {
			return 0, err
		}
		if err := rewarddb.MarkClaimed(ctx, t.w.Tx, c.ID, t.w.Cmd.RequestID, t.w.Now); err != nil {
			return 0, err
		}
		n++
	}
	return n, nil
}

// pieces are an entry's instances, locked, as pieces to place.
func (t *taker) pieces(ctx context.Context, ids []int64) ([]piece, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	items, err := t.st.Lock(ctx, ids...)
	if err != nil {
		return nil, err
	}
	out := make([]piece, 0, len(ids))
	for _, id := range ids {
		it := items[id]
		tp := t.rules.templates[it.TemplateID]
		p := piece{template: it.TemplateID, amount: it.Amount, limit: max(tp.limit, it.Amount), source: it.Source.Class,
			equipment: it.Kind == instance.KindEquipment, container: tp.container, item: &it}
		if p.container == "" {
			p.container = ContainerBag
		}
		out = append(out, p)
	}
	return out, nil
}

// fits plans the pieces on copies of the shelves.
func fits(sh map[string]*shelf, ps []piece, character int64) bool {
	trial := map[string]*shelf{}
	for k, s := range sh {
		trial[k] = s.clone()
	}
	for _, p := range ps {
		if _, ok := trial[p.container].place(p, character); !ok {
			return false
		}
	}
	return true
}

// move merges each instance into a matching stack or moves it whole into a
// free slot.
func (t *taker) move(ctx context.Context, sh map[string]*shelf, ps []piece) error {
	for _, p := range ps {
		box := sh[p.container]
		l, ok := box.place(p, t.w.Cmd.Actor)
		if !ok {
			return fmt.Errorf("%w: planned piece %d no longer fits", tx.ErrInvariant, p.item.ID)
		}
		if l.into != nil {
			if _, _, err := instance.Merge(ctx, t.st, t.op, p.item.ID, p.item.Version, l.into.ID, l.into.Version,
				p.amount, p.limit); err != nil {
				return err
			}
			continue
		}
		at := instance.InSlot(instance.LocBag, box.id, box.kind, l.slots[0], t.w.Cmd.Actor)
		if _, err := instance.Move(ctx, t.st, t.op, p.item.ID, p.item.Version, at); err != nil {
			return err
		}
	}
	return nil
}

// promote moves queued entries up in order while the stash has room.
func promote(ctx context.Context, w *tx.Work, capacity int) error {
	open, err := rewarddb.OpenClaims(ctx, w.Tx, w.Cmd.Actor, true)
	if err != nil {
		return err
	}
	available, _ := countOpen(open)
	for _, c := range open {
		if available >= capacity {
			break
		}
		if c.State != rewarddb.ClaimDelivering {
			continue
		}
		if err := rewarddb.MakeAvailable(ctx, w.Tx, c.ID, w.Now); err != nil {
			return err
		}
		available++
	}
	return nil
}

// failed maps a primitive error: business errors are REJECTED with their
// code, an unknown stored location freezes the path, anything else is an
// error the executor answers as retryable.
func failed(err error) (tx.Outcome, error) {
	if errors.Is(err, instance.ErrUnknownLocation) {
		return tx.Outcome{}, fmt.Errorf("%w: %w", tx.ErrInvariant, err)
	}
	if code := instance.Code(err); code != pb.ErrorCode_ERROR_CODE_INTERNAL {
		return tx.Reject(code), nil
	}
	return tx.Outcome{}, err
}
