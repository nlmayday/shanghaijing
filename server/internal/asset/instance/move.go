package instance

import (
	"context"
	"fmt"
)

// Move changes an instance's place along a registered edge: the source is
// locked, the version checked, the owner change and the target container's
// capacity, kind, owner and slot checked, then one update moves it (no
// copy-then-delete, 15 §5). It writes a MOVED ledger row and queues
// asset.instance.moved.
func Move(ctx context.Context, st Store, op *Op, itemID, expected int64, to Place) (Item, error) {
	if err := op.validate(); err != nil {
		return Item{}, err
	}
	cur, err := lockOne(ctx, st, itemID, expected)
	if err != nil {
		return cur, err
	}
	if to.Location.Terminal() {
		return cur, fmt.Errorf("%w: use Destroy to end an instance", ErrBadInput)
	}
	if err := AllowedMove(cur.Place.Location, to.Location); err != nil {
		return cur, err
	}
	if err := checkShape(to); err != nil {
		return cur, err
	}
	if err := checkOwnerChange(ctx, st, cur.Place, to); err != nil {
		return cur, err
	}
	if err := touchContainers(ctx, st, op.Now, cur.ID, to, cur.Place); err != nil {
		return cur, err
	}
	next, err := markOnOwnerChange(ctx, st, cur, cur.Place, to)
	if err != nil {
		return cur, err
	}
	next.Place = to
	next.AcquiredAt = AcquiredAfter(cur.Place, cur.AcquiredAt, to, op.Now)
	if next, err = update(ctx, st, next, cur.Version, op.Now); err != nil {
		return cur, err
	}
	from := cur.Place
	if err := writeStep(ctx, st, op, step{itemID: cur.ID, kind: evMoved, from: &from, to: to,
		amountFrom: cur.Amount, amountTo: cur.Amount}); err != nil {
		return cur, err
	}
	emitMoved(op, next, from, to, cur.Amount)
	return next, nil
}

// Destroy ends an instance: CONSUMED (used, spent as input) or DESTROYED
// (discarded, expired, salvaged). The row keeps its owner and amount for the
// audit; it leaves its container and can never change again (§3 invariant
// 2; the database refuses any later UPDATE). The op's business type is the
// event's reason.
func Destroy(ctx context.Context, st Store, op *Op, itemID, expected int64, terminal Location) (Item, error) {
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
	if err := AllowedMove(cur.Place.Location, terminal); err != nil {
		return cur, err
	}
	end := Place{Location: terminal, Slot: NoSlot, OwnerChar: cur.Place.OwnerChar, OwnerAccount: cur.Place.OwnerAccount}
	if err := touchContainers(ctx, st, op.Now, cur.ID, end, cur.Place); err != nil {
		return cur, err
	}
	next := cur
	next.Place = end
	if next, err = update(ctx, st, next, cur.Version, op.Now); err != nil {
		return cur, err
	}
	kind := evDestroyed
	if terminal == LocConsumed {
		kind = evConsumed
	}
	from := cur.Place
	if err := writeStep(ctx, st, op, step{itemID: cur.ID, kind: kind, from: &from, to: end,
		amountFrom: cur.Amount, amountTo: 0}); err != nil {
		return cur, err
	}
	reason := op.BusinessType
	if reason == "" {
		reason = string(terminal)
	}
	emitDestroyed(op, next, reason)
	return next, nil
}
