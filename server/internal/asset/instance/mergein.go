package instance

import (
	"context"
	"fmt"
)

// evMergedIn is the ledger step of MergeIn (persist README §8.10.2, 00023).
const evMergedIn = "MERGED_IN"

// MergeIn adds amount newly produced pieces to a live stack instead of
// creating a new instance (ISS-277①: a refund merges back into a stack of
// the same template, binding, source class, lock state and expiry, which
// the caller chooses). There is no source instance, so the ledger gets one
// MERGED_IN row on the stack, in place, from its amount to the new amount,
// under the op's request and root event (the producing event, for a refund
// compensation:<use request>). The result may not exceed limit, the
// template's stack limit read from configuration by the caller.
// sourceType is the producing source class (06_data/03 §2; a refund is
// COMPENSATION); it goes into the asset.instance.merged_in BUSINESS event
// queued for after the commit (ISS-278), so production metrics see the
// pieces that create no instance. Every path that adds to an existing
// stack goes through here.
func MergeIn(ctx context.Context, st Store, op *Op, itemID, expected, amount, limit int64,
	sourceType string) (Item, error) {
	if err := op.validate(); err != nil {
		return Item{}, err
	}
	if !sourceClasses[sourceType] {
		return Item{}, fmt.Errorf("%w: merge-in source class %q", ErrBadInput, sourceType)
	}
	cur, err := lockOne(ctx, st, itemID, expected)
	if err != nil {
		return cur, err
	}
	if err := checkMergeIn(cur, amount, limit); err != nil {
		return cur, err
	}
	if err := touchContainers(ctx, st, op.Now, cur.ID, Place{Slot: NoSlot}, cur.Place); err != nil {
		return cur, err
	}
	next, err := markForOwner(ctx, st, cur, cur.Place) // new pieces for the owner (ISS-407)
	if err != nil {
		return cur, err
	}
	next.Amount = cur.Amount + amount
	next.AcquiredAt = AcquiredAfter(Place{}, cur.AcquiredAt, cur.Place, op.Now) // newly produced pieces
	if next, err = update(ctx, st, next, cur.Version, op.Now); err != nil {
		return cur, err
	}
	at := cur.Place
	if err := writeStep(ctx, st, op, step{itemID: cur.ID, kind: evMergedIn, from: &at, to: at,
		amountFrom: cur.Amount, amountTo: next.Amount}); err != nil {
		return cur, err
	}
	emitMergedIn(op, next, amount, sourceType)
	return next, nil
}

func checkMergeIn(cur Item, amount, limit int64) error {
	switch {
	case cur.Place.Location.Terminal():
		return fmt.Errorf("%w: merge into a terminal stack", ErrTerminal)
	case cur.Kind != KindStack:
		return fmt.Errorf("%w: only stacks take a merge", ErrStackMismatch)
	case limit <= 0:
		return fmt.Errorf("%w: stack limit %d", ErrBadInput, limit)
	case amount < 1:
		return fmt.Errorf("%w: merge in %d", ErrSplitAmount, amount)
	case cur.Amount+amount > limit:
		return fmt.Errorf("%w: %d + %d > %d", ErrStackLimit, cur.Amount, amount, limit)
	}
	return nil
}
