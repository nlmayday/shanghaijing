package instance

import (
	"context"
	"fmt"
	"slices"
)

// SwapIn exchanges two instances' places in one change: in (in a grid slot)
// takes the place out holds, and out takes in's grid slot (总指挥
// 2026-12-14, P2-B07 contract change: replacing a worn piece swaps in
// place, so a full bag does not refuse it). Both are locked in ID order and
// version-checked. The slot indexes are not deferrable, so in first steps
// aside to a slot past its container's capacity (no ledger row, as
// Rearrange parks), then out moves to in's old slot and in to out's old
// place: in's version rises by two, out's by one. One MOVED ledger row and
// one asset.instance.moved event per instance.
func SwapIn(ctx context.Context, st Store, op *Op, inID, inExpected, outID, outExpected int64) (Item, Item, error) {
	if err := op.validate(); err != nil {
		return Item{}, Item{}, err
	}
	in, out, err := lockPair(ctx, st, inID, inExpected, outID, outExpected)
	if err != nil {
		return in, out, err
	}
	bag, err := swapContainers(ctx, st, op, in, out)
	if err != nil {
		return in, out, err
	}
	parked := in
	parked.Place.Slot = bag.Capacity
	if parked, err = update(ctx, st, parked, in.Version, op.Now); err != nil {
		return in, out, err
	}
	movedOut, err := swapStep(ctx, st, op, out, out.Version, in.Place)
	if err != nil {
		return in, out, err
	}
	parked.Place = in.Place // the ledger's from is the real slot, not the park
	movedIn, err := swapStep(ctx, st, op, parked, parked.Version, out.Place)
	return movedIn, movedOut, err
}

// lockPair locks two distinct instances in ID order and checks their
// versions.
func lockPair(ctx context.Context, st Store, a, av, b, bv int64) (Item, Item, error) {
	if a == b {
		return Item{}, Item{}, fmt.Errorf("%w: swap of %d with itself", ErrBadInput, a)
	}
	ids := []int64{a, b}
	slices.Sort(ids)
	got, err := st.Lock(ctx, ids...)
	if err != nil {
		return Item{}, Item{}, err
	}
	x, err := checkVersion(got[a], av)
	if err != nil {
		return x, got[b], err
	}
	y, err := checkVersion(got[b], bv)
	return x, y, err
}

// swapContainers checks both edges and locks (and bumps) the containers;
// it returns in's grid container.
func swapContainers(ctx context.Context, st Store, op *Op, in, out Item) (Container, error) {
	switch {
	case in.Place.Location.Terminal() || out.Place.Location.Terminal():
		return Container{}, fmt.Errorf("%w: swap of %d and %d", ErrTerminal, in.ID, out.ID)
	case in.Place.ContainerID <= 0 || in.Place.Slot < 0 || out.Place.ContainerID <= 0:
		return Container{}, fmt.Errorf("%w: swap needs %d in a grid slot and %d in a container", ErrSlotInvalid, in.ID, out.ID)
	}
	for _, e := range [][2]Place{{in.Place, out.Place}, {out.Place, in.Place}} {
		if err := AllowedMove(e[0].Location, e[1].Location); err != nil {
			return Container{}, err
		}
		if err := checkOwnerChange(ctx, st, e[0], e[1]); err != nil {
			return Container{}, err
		}
	}
	ids := []int64{in.Place.ContainerID, out.Place.ContainerID}
	slices.Sort(ids)
	got, err := st.Containers(ctx, slices.Compact(ids), op.Now)
	if err != nil {
		return Container{}, fmt.Errorf("instance: lock containers: %w", err)
	}
	bag, okIn := got[in.Place.ContainerID]
	_, okOut := got[out.Place.ContainerID]
	if !okIn || !okOut {
		return Container{}, fmt.Errorf("%w: swap containers missing", ErrSlotInvalid)
	}
	return bag, nil
}

// swapStep moves cur (at version old) to to and writes its ledger row and
// event, from cur's place.
func swapStep(ctx context.Context, st Store, op *Op, cur Item, old int64, to Place) (Item, error) {
	from := cur.Place
	next, err := markOnOwnerChange(ctx, st, cur, from, to)
	if err != nil {
		return cur, err
	}
	next.Place = to
	next.AcquiredAt = AcquiredAfter(from, cur.AcquiredAt, to, op.Now)
	next, err = update(ctx, st, next, old, op.Now)
	if err != nil {
		return cur, err
	}
	if err := writeStep(ctx, st, op, step{itemID: cur.ID, kind: evMoved, from: &from, to: to,
		amountFrom: cur.Amount, amountTo: cur.Amount}); err != nil {
		return cur, err
	}
	emitMoved(op, next, from, to, cur.Amount)
	return next, nil
}
