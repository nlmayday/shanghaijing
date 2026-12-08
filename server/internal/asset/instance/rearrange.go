package instance

import (
	"context"
	"fmt"
	"slices"
)

// Rearrange gives instances of one grid container new slots in one change:
// a manual move into a free slot, a swap of two slots, or a sort that
// submits a whole new arrangement (15 §6.2). The instances are locked in ID
// order and version-checked (expected, when given for an ID); every new
// slot must lie inside the container's capacity, be used once, and be free
// or freed by another instance of the same change. The slot index is not
// deferrable, so the moving instances first step aside to slots past the
// capacity and then take their new slots, all in the caller's transaction
// (each moved instance's version therefore rises by two). One MOVED ledger
// row and one asset.instance.moved event per instance that changed slot.
func Rearrange(ctx context.Context, st Store, op *Op, containerID int64, moves map[int64]int, expected map[int64]int64) ([]Item, error) {
	if err := op.validate(); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(moves))
	for id := range moves {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	got, err := st.Lock(ctx, ids...)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if err := checkRearrange(got[id], containerID, expected); err != nil {
			return nil, err
		}
	}
	cs, err := st.Containers(ctx, []int64{containerID}, op.Now)
	if err != nil {
		return nil, fmt.Errorf("instance: lock container: %w", err)
	}
	c, ok := cs[containerID]
	if !ok {
		return nil, fmt.Errorf("%w: container %d missing", ErrSlotInvalid, containerID)
	}
	if err := checkTargets(ctx, st, got, moves, c.Capacity); err != nil {
		return nil, err
	}
	return applyRearrange(ctx, st, op, got, ids, moves, c.Capacity)
}

func checkRearrange(it Item, containerID int64, expected map[int64]int64) error {
	switch {
	case it.Place.Location.Terminal():
		return fmt.Errorf("%w: item %d", ErrTerminal, it.ID)
	case it.Place.ContainerID != containerID || it.Place.Slot < 0:
		return fmt.Errorf("%w: item %d is not in a grid slot of container %d", ErrSlotInvalid, it.ID, containerID)
	}
	if v, ok := expected[it.ID]; ok && v != it.Version {
		return &VersionError{Expected: v, Current: it}
	}
	return nil
}

// checkTargets: inside the capacity, each slot used once, and free or left
// by an instance of the same change.
func checkTargets(ctx context.Context, st Store, got map[int64]Item, moves map[int64]int, capacity int) error {
	leaving := map[int]bool{}
	for id := range moves {
		leaving[got[id].Place.Slot] = true
	}
	used := map[int]bool{}
	for id, slot := range moves {
		if slot < 0 || slot >= capacity || used[slot] {
			return fmt.Errorf("%w: slot %d (capacity %d)", ErrSlotInvalid, slot, capacity)
		}
		used[slot] = true
		if leaving[slot] {
			continue
		}
		p := got[id].Place
		p.Slot = slot
		taken, err := st.SlotTaken(ctx, id, p)
		if err != nil {
			return fmt.Errorf("instance: slot check: %w", err)
		}
		if taken {
			return fmt.Errorf("%w: slot %d occupied", ErrSlotInvalid, slot)
		}
	}
	return nil
}

func applyRearrange(ctx context.Context, st Store, op *Op, got map[int64]Item, ids []int64, moves map[int64]int, capacity int) ([]Item, error) {
	var changed []Item
	for _, id := range ids {
		if got[id].Place.Slot != moves[id] {
			changed = append(changed, got[id])
		}
	}
	parked := make([]Item, len(changed))
	for i, it := range changed {
		next := it
		next.Place.Slot = capacity + i
		var err error
		if parked[i], err = update(ctx, st, next, it.Version, op.Now); err != nil {
			return nil, err
		}
	}
	out := make([]Item, len(changed))
	for i, it := range parked {
		next := it
		next.Place.Slot = moves[it.ID]
		var err error
		if out[i], err = update(ctx, st, next, it.Version, op.Now); err != nil {
			return nil, err
		}
		from := changed[i].Place
		if err := writeStep(ctx, st, op, step{itemID: it.ID, kind: evMoved, from: &from, to: next.Place,
			amountFrom: it.Amount, amountTo: it.Amount}); err != nil {
			return nil, err
		}
		emitMoved(op, out[i], from, next.Place, it.Amount)
	}
	return out, nil
}
