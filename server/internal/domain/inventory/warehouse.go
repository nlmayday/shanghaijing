package inventory

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
)

// Warehouse deposit and withdrawal (P2-B08; 15 §7). Both move whole
// instances, or split a stack when only part of it is asked for (amount 0,
// or the whole amount, moves the instance itself). Moved and split
// instances keep their template, binding, source and root event, so a
// transfer through the account warehouse changes only the owner. Every
// item is checked before anything changes; one refused item refuses the
// command. Stacks are not merged on arrival (ISS-260: merging is its own
// command). Deposits need no NPC distance check yet: the map loop has no
// warehouse NPC to measure against (P2-S04).

// transfer is one item of a deposit or withdrawal.
type transfer struct {
	it     instance.Item
	amount int64 // 0: the whole instance
	to     instance.Place
}

// parseTransfers reads the body's items: every ID listed in target_ids,
// each once, amounts not negative.
func (c *cmdCtx) parseTransfers(items []*pb.ItemAmount) ([]int64, []int64, bool) {
	var ids, amounts []int64
	for _, ia := range items {
		id, ok := c.target(ia.GetItemId())
		if !ok || ia.GetAmount() < 0 || slices.Contains(ids, id) {
			return nil, nil, false
		}
		ids, amounts = append(ids, id), append(amounts, ia.GetAmount())
	}
	return ids, amounts, len(ids) > 0 && len(ids) == len(c.w.Cmd.TargetIDs)
}

func warehouseKind(k pb.ContainerKind) bool {
	return k == pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE || k == pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE
}

// freeSlots lists a container's free grid slots, ascending.
func (c *cmdCtx) freeSlots(ctx context.Context, cont itemdb.ContainerRow) ([]int, error) {
	items, err := c.st.ItemsIn(ctx, cont.ID)
	if err != nil {
		return nil, err
	}
	taken := map[int]bool{}
	for _, it := range items {
		taken[it.Place.Slot] = true
	}
	var free []int
	for s := 0; s < cont.Capacity; s++ {
		if !taken[s] {
			free = append(free, s)
		}
	}
	return free, nil
}

func (h handlers) deposit(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetWarehouseDeposit()
	return h.shift(ctx, w, b.GetWarehouse(), pb.ContainerKind_CONTAINER_KIND_BAG, b.GetItems(), b != nil)
}

func (h handlers) withdraw(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetWarehouseWithdraw()
	return h.shift(ctx, w, pb.ContainerKind_CONTAINER_KIND_BAG, b.GetWarehouse(), b.GetItems(), b != nil)
}

// shift moves the items from the from container into free slots of the
// to container; exactly one side is a warehouse.
func (h handlers) shift(ctx context.Context, w *tx.Work, to, from pb.ContainerKind, items []*pb.ItemAmount, present bool) (tx.Outcome, error) {
	c := h.begin(w)
	ids, amounts, ok := c.parseTransfers(items)
	if !present || !ok || !(warehouseKind(to) || warehouseKind(from)) {
		return invalid()
	}
	plan, refused, err := h.planShift(ctx, c, to, from, ids, amounts)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	for _, t := range plan {
		if err := c.apply(ctx, t); err != nil {
			return c.fail(ctx, err, from, to)
		}
	}
	return c.done(ctx, from, to)
}

// planShift locks and checks every item and assigns its target slot.
func (h handlers) planShift(ctx context.Context, c *cmdCtx, to, from pb.ContainerKind, ids, amounts []int64) ([]transfer, *tx.Outcome, error) {
	if out, err := c.actorStatus(ctx); out != nil || err != nil {
		return nil, out, err
	}
	got, err := c.st.Lock(ctx, ids...)
	if err != nil {
		out, ferr := c.fail(ctx, err)
		return nil, &out, ferr
	}
	src, srcFound, err := c.st.ContainerOf(ctx, c.w.Cmd.Actor, c.w.Cmd.Account, kindName(from))
	if err != nil {
		return nil, nil, err
	}
	dst, dstFound, err := c.st.ContainerOf(ctx, c.w.Cmd.Actor, c.w.Cmd.Account, kindName(to))
	if err != nil || !srcFound || !dstFound {
		out := notFound(srcFound && dstFound)
		return nil, &out, err
	}
	free, err := c.freeSlots(ctx, dst)
	if err != nil {
		return nil, nil, err
	}
	exp := c.expected()
	plan := make([]transfer, 0, len(ids))
	for i, id := range ids {
		it := got[id]
		if code := h.shiftBlock(c, it, src.ID, to); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			out := tx.Reject(code)
			return nil, &out, nil
		}
		if v, has := exp[id]; has && v != it.Version {
			out, err := c.fail(ctx, &instance.VersionError{Expected: v, Current: it}, from, to)
			return nil, &out, err
		}
		if len(free) == 0 {
			out := fullOutcome(true, to)
			return nil, &out, nil
		}
		plan = append(plan, transfer{it: it, amount: amounts[i], to: c.slotPlace(to, dst.ID, free[0])})
		free = free[1:]
	}
	return plan, nil, nil
}

// shiftBlock is the reason an item may not leave container src for a
// container of kind to (15 §7), or UNSPECIFIED. Instances that are worn,
// in escrow or pending never sit in a bag or warehouse slot.
func (h handlers) shiftBlock(c *cmdCtx, it instance.Item, src int64, to pb.ContainerKind) pb.ErrorCode {
	switch {
	case !c.owns(it) || it.Place.Location.Terminal():
		return pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND
	case h.quest(it):
		return pb.ErrorCode_ERROR_CODE_WAREHOUSE_NOT_ALLOWED
	case it.Place.ContainerID != src:
		return pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND
	case to != pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE:
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	case it.Binding == instance.BoundToCharacter:
		return pb.ErrorCode_ERROR_CODE_WAREHOUSE_BINDING_FORBIDDEN
	case it.Locked:
		// A locked instance may be stored in the character's own warehouse
		// only (15 §6.2); the account warehouse is a transfer path.
		return pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// slotPlace is a grid slot of the actor's container of kind k.
func (c *cmdCtx) slotPlace(k pb.ContainerKind, containerID int64, slot int) instance.Place {
	if k == pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE {
		return instance.InAccountWarehouse(containerID, slot, c.w.Cmd.Account)
	}
	name := kindName(k)
	return instance.InSlot(instance.Location(name), containerID, name, slot, c.w.Cmd.Actor)
}

// actorStatus refuses the command when the acting character is no longer
// ACTIVE (15 §3.3, §7): in the deletion grace period it cannot log in and
// its warehouse is closed, so its own deposits and withdrawals are refused
// (CHARACTER_PENDING_DELETE); a purged or missing one is CHARACTER_NOT_FOUND.
// The row is share-locked in the command's transaction, the same one that
// checks capacity. Other characters never reach this character's warehouse:
// containers resolve by the acting character and instances by owner.
func (c *cmdCtx) actorStatus(ctx context.Context) (*tx.Outcome, error) {
	state, err := c.st.LockLifecycle(ctx, c.w.Cmd.Actor)
	var code pb.ErrorCode
	switch {
	case errors.Is(err, instance.ErrNotFound):
		code = pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND
	case err != nil:
		return nil, fmt.Errorf("warehouse: actor status: %w", err)
	case state == "ACTIVE":
		return nil, nil
	case state == "PENDING_DELETE":
		code = pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE
	default:
		code = pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND
	}
	out := tx.Reject(code)
	return &out, nil
}

// apply moves the whole instance, or splits the asked part off a stack.
func (c *cmdCtx) apply(ctx context.Context, t transfer) error {
	if t.amount == 0 || t.amount == t.it.Amount || t.it.Kind != instance.KindStack {
		_, err := instance.Move(ctx, c.st, c.op, t.it.ID, t.it.Version, t.to)
		return err
	}
	_, _, err := instance.Split(ctx, c.st, c.op, t.it.ID, t.it.Version, t.amount, int64(c.w.IDs.Next()), t.to)
	return err
}
