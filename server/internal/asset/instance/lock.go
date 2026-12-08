package instance

import (
	"context"
	"fmt"
)

// Ledger event types of lock changes (item_events).
const (
	evLocked   = "LOCKED"
	evUnlocked = "UNLOCKED"
)

// SetLocked locks or unlocks an instance (15 §6.2: a locked instance cannot
// be discarded, salvaged or traded; it can still be worn and stored). The
// instance stays where it is; the change bumps the version and writes a
// LOCKED or UNLOCKED ledger row, from which the unlock cooldown is read.
// An instance already in the asked state is returned unchanged with no
// row.
func SetLocked(ctx context.Context, st Store, op *Op, itemID, expected int64, locked bool) (Item, error) {
	if err := op.validate(); err != nil {
		return Item{}, err
	}
	cur, err := lockOne(ctx, st, itemID, expected)
	if err != nil {
		return cur, err
	}
	if cur.Place.Location.Terminal() {
		return cur, fmt.Errorf("%w: lock a terminal instance", ErrTerminal)
	}
	if cur.Locked == locked {
		return cur, nil
	}
	next := cur
	next.Locked = locked
	if next, err = update(ctx, st, next, cur.Version, op.Now); err != nil {
		return cur, err
	}
	kind := evUnlocked
	if locked {
		kind = evLocked
	}
	at := cur.Place
	if err := writeStep(ctx, st, op, step{itemID: cur.ID, kind: kind, from: &at, to: at,
		amountFrom: cur.Amount, amountTo: cur.Amount}); err != nil {
		return cur, err
	}
	return next, nil
}

// Reduce takes amount (1 … the stack's amount) off a stack: used
// (terminal CONSUMED) or discarded (DESTROYED). Part of a stack stays in
// its slot with a ledger row of the terminal's type recording the amounts
// before and after; the whole stack goes through Destroy.
func Reduce(ctx context.Context, st Store, op *Op, itemID, expected, amount int64, terminal Location) (Item, error) {
	if err := op.validate(); err != nil {
		return Item{}, err
	}
	if !terminal.Terminal() {
		return Item{}, fmt.Errorf("%w: %q is not a terminal location", ErrBadInput, terminal)
	}
	cur, err := lockOne(ctx, st, itemID, expected)
	if err != nil {
		return cur, err
	}
	switch {
	case cur.Place.Location.Terminal():
		return cur, fmt.Errorf("%w: reduce a terminal instance", ErrTerminal)
	case amount < 1 || amount > cur.Amount:
		return cur, fmt.Errorf("%w: reduce %d of %d", ErrSplitAmount, amount, cur.Amount)
	case amount == cur.Amount:
		return Destroy(ctx, st, op, itemID, cur.Version, terminal)
	case cur.Kind != KindStack:
		return cur, fmt.Errorf("%w: only stacks are reduced in part", ErrStackMismatch)
	}
	if err := AllowedMove(cur.Place.Location, terminal); err != nil {
		return cur, err
	}
	next := cur
	next.Amount = cur.Amount - amount
	if next, err = update(ctx, st, next, cur.Version, op.Now); err != nil {
		return cur, err
	}
	kind := evDestroyed
	if terminal == LocConsumed {
		kind = evConsumed
	}
	at := cur.Place
	if err := writeStep(ctx, st, op, step{itemID: cur.ID, kind: kind, from: &at, to: at,
		amountFrom: cur.Amount, amountTo: next.Amount}); err != nil {
		return cur, err
	}
	return next, nil
}
