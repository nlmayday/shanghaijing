package inventory

import (
	"cmp"
	"context"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// move puts an instance into a slot of its own container (15 §6.2 手动位置);
// an occupied slot swaps the two. Moves between containers go through the
// warehouse and equip commands, which carry their own checks.
func (h handlers) move(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetItemMove()
	c := begin(w)
	id, ok := c.target(b.GetItemId())
	if b == nil || !ok {
		return invalid()
	}
	kind := b.GetToContainer()
	if !gridKind(kind) {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	}
	it, refused, err := c.lockOwned(ctx, id)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	if it.Place.ContainerKind != kindName(kind) {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	}
	slot := int(b.GetToSlot())
	moves := map[int64]int{id: slot}
	if slot != it.Place.Slot {
		occupant, err := c.st.ItemAt(ctx, it.Place.ContainerID, slot)
		if err != nil {
			return tx.Outcome{}, err
		}
		if occupant != 0 {
			moves[occupant] = it.Place.Slot
		}
	}
	if _, err := instance.Rearrange(ctx, c.st, c.op, it.Place.ContainerID, moves, c.expected()); err != nil {
		return c.fail(ctx, err, kind)
	}
	return c.done(ctx, kind)
}

// split takes amount (1 … amount−1, 15 §6.1) off a stack into an empty slot
// of the same container; the new stack keeps template, binding, source and
// expiry. A container without a free slot is BAG_FULL.
func (h handlers) split(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetStackSplit()
	c := begin(w)
	id, ok := c.target(b.GetStackId())
	if b == nil || !ok {
		return invalid()
	}
	kind := b.GetToContainer()
	if !gridKind(kind) {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	}
	it, refused, err := c.lockOwned(ctx, id)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	if it.Place.ContainerKind != kindName(kind) {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	}
	full, err := c.full(ctx, it.Place.ContainerID, kind)
	if err != nil || full {
		return fullOutcome(full, kind), err
	}
	to := it.Place
	to.Slot = int(b.GetToSlot())
	exp, has := c.expected()[id]
	if !has {
		exp = it.Version
	}
	if _, _, err := instance.Split(ctx, c.st, c.op, id, exp, b.GetAmount(), int64(w.IDs.Next()), to); err != nil {
		return c.fail(ctx, err, kind)
	}
	return c.done(ctx, kind)
}

// sort submits one new arrangement of a container (15 §6.2 一次性提交明确的
// 整理版本): its instances packed into slots 0, 1, … in a stable order. The
// instances themselves (IDs, amounts, bindings) do not change. The order is
// provisional (the design names none): equipment before stacks, then
// template, binding, source class, expiry, larger amount first, ID.
func (h handlers) sort(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetContainerSort()
	c := begin(w)
	if b == nil {
		return invalid()
	}
	kind := b.GetContainer()
	if !gridKind(kind) {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	}
	cont, found, err := c.st.ContainerOf(ctx, w.Cmd.Actor, w.Cmd.Account, kindName(kind))
	if err != nil || !found {
		return notFound(found), err
	}
	if v, has := c.expected()[cont.ID]; has && v != cont.Version {
		out := tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION)
		out.Views, err = c.views(ctx, kind)
		return out, err
	}
	items, err := c.st.ItemsIn(ctx, cont.ID)
	if err != nil {
		return tx.Outcome{}, err
	}
	slices.SortStableFunc(items, sortOrder)
	moves, changed := map[int64]int{}, false
	for i, it := range items {
		moves[it.ID] = i
		changed = changed || it.Place.Slot != i
	}
	if changed {
		if _, err := instance.Rearrange(ctx, c.st, c.op, cont.ID, moves, nil); err != nil {
			return c.fail(ctx, err, kind)
		}
	}
	return c.done(ctx, kind)
}

func sortOrder(a, b instance.Item) int {
	return cmp.Or(cmp.Compare(kindRank(a.Kind), kindRank(b.Kind)), cmp.Compare(a.TemplateID, b.TemplateID),
		cmp.Compare(a.Binding, b.Binding), cmp.Compare(a.Source.Class, b.Source.Class), a.ExpiresAt.Compare(b.ExpiresAt),
		cmp.Compare(b.Amount, a.Amount), cmp.Compare(a.ID, b.ID))
}

func kindRank(k instance.Kind) int {
	if k == instance.KindEquipment {
		return 0
	}
	return 1
}

// full reports a container with no free slot.
func (c *cmdCtx) full(ctx context.Context, containerID int64, kind pb.ContainerKind) (bool, error) {
	cont, found, err := c.st.ContainerOf(ctx, c.w.Cmd.Actor, c.w.Cmd.Account, kindName(kind))
	if err != nil || !found || cont.ID != containerID {
		return false, err
	}
	items, err := c.st.ItemsIn(ctx, containerID)
	if err != nil {
		return false, err
	}
	return len(items) >= cont.Capacity, nil
}

// fullOutcome is BAG_FULL (WAREHOUSE_FULL for warehouses) when full.
func fullOutcome(full bool, kind pb.ContainerKind) tx.Outcome {
	if !full {
		return tx.Outcome{}
	}
	if kind == pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE || kind == pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_WAREHOUSE_FULL)
	}
	return tx.Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL)
}

func notFound(found bool) tx.Outcome {
	if found {
		return tx.Outcome{}
	}
	return tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
}

func deref(o *tx.Outcome) tx.Outcome {
	if o == nil {
		return tx.Outcome{}
	}
	return *o
}
