package instance

import (
	"context"
	"fmt"
)

// CanStack checks the merge rule of 15 §6.1: two live stacks of the same
// template, binding and bound owner, source class, test mark (ISS-407) and
// expiry. Different binding states never mix, so a merge can neither lose
// a binding, launder a source nor clear a test mark.
func CanStack(a, b Item) error {
	switch {
	case a.ID == b.ID:
		return fmt.Errorf("%w: item %d with itself", ErrBadInput, a.ID)
	case a.Place.Location.Terminal() || b.Place.Location.Terminal():
		return fmt.Errorf("%w: merge with a terminal stack", ErrTerminal)
	case a.Kind != KindStack || b.Kind != KindStack:
		return fmt.Errorf("%w: only stacks merge", ErrStackMismatch)
	case a.TemplateID != b.TemplateID, a.Binding != b.Binding, a.BoundOwnerID != b.BoundOwnerID,
		a.Source.Class != b.Source.Class, a.TestMarked() != b.TestMarked(), !a.ExpiresAt.Equal(b.ExpiresAt):
		return fmt.Errorf("%w: items %d and %d", ErrStackMismatch, a.ID, b.ID)
	}
	return nil
}

// Split takes amount (1 … amount−1, 15 §6.1) off a stack into a new stack
// newID at to. The new stack keeps template, binding, source, root event
// and expiry; the total is conserved. Both rows get a SPLIT ledger entry
// and the new stack's arrival is queued as asset.instance.moved.
func Split(ctx context.Context, st Store, op *Op, itemID, expected, amount, newID int64, to Place) (Item, Item, error) {
	if err := op.validate(); err != nil {
		return Item{}, Item{}, err
	}
	cur, err := lockOne(ctx, st, itemID, expected)
	if err != nil {
		return cur, Item{}, err
	}
	if err := checkSplit(cur, amount, newID, to); err != nil {
		return cur, Item{}, err
	}
	if err := checkOwnerChange(ctx, st, cur.Place, to); err != nil {
		return cur, Item{}, err
	}
	if err := touchContainers(ctx, st, op.Now, newID, to, cur.Place); err != nil {
		return cur, Item{}, err
	}
	child, err := markOnOwnerChange(ctx, st, cur, cur.Place, to)
	if err != nil {
		return cur, Item{}, err
	}
	child.ID, child.Amount, child.Place, child.Version, child.ReplacesItemID = newID, amount, to, 0, 0
	child.AcquiredAt = AcquiredAfter(cur.Place, cur.AcquiredAt, to, op.Now)
	if err := st.Insert(ctx, child, op.Now); err != nil {
		return cur, Item{}, err
	}
	src := cur
	src.Amount = cur.Amount - amount
	if src, err = update(ctx, st, src, cur.Version, op.Now); err != nil {
		return cur, Item{}, err
	}
	from := cur.Place
	if err := writeStep(ctx, st, op, step{itemID: cur.ID, kind: evSplit, from: &from, to: from,
		amountFrom: cur.Amount, amountTo: src.Amount}); err != nil {
		return cur, Item{}, err
	}
	if err := writeStep(ctx, st, op, step{itemID: newID, kind: evSplit, from: &from, to: to, amountTo: amount}); err != nil {
		return cur, Item{}, err
	}
	emitMoved(op, child, from, to, amount)
	return src, child, nil
}

func checkSplit(cur Item, amount, newID int64, to Place) error {
	switch {
	case cur.Place.Location.Terminal():
		return fmt.Errorf("%w: split a terminal stack", ErrTerminal)
	case cur.Kind != KindStack:
		return fmt.Errorf("%w: only stacks split", ErrStackMismatch)
	case amount < 1 || amount > cur.Amount-1:
		return fmt.Errorf("%w: %d of %d", ErrSplitAmount, amount, cur.Amount)
	case newID <= 0 || newID == cur.ID:
		return fmt.Errorf("%w: new stack ID %d", ErrBadInput, newID)
	case to.Location.Terminal():
		return fmt.Errorf("%w: split into a terminal location", ErrBadInput)
	}
	if to.Location != cur.Place.Location {
		if err := AllowedMove(cur.Place.Location, to.Location); err != nil {
			return err
		}
	}
	return checkShape(to)
}

// Merge moves amount (1 … src amount) from src into dst, both locked in ID
// order and version-checked; the result may not exceed limit, the
// template's stack limit read from configuration by the caller. A source
// emptied by the merge becomes CONSUMED, keeping its last amount on the row
// for the audit (the ledger records 0). Both rows get a MERGED entry.
func Merge(ctx context.Context, st Store, op *Op, src, srcVer, dst, dstVer, amount, limit int64) (Item, Item, error) {
	if err := op.validate(); err != nil {
		return Item{}, Item{}, err
	}
	got, err := st.Lock(ctx, src, dst)
	if err != nil {
		return Item{}, Item{}, err
	}
	s, d := got[src], got[dst]
	if _, err := checkVersion(s, srcVer); err != nil {
		return s, d, err
	}
	if _, err := checkVersion(d, dstVer); err != nil {
		return s, d, err
	}
	if ownerlessGround(s.Place) {
		// Picked-up pieces join the picker's holding (ISS-407).
		if s, err = markForOwner(ctx, st, s, d.Place); err != nil {
			return got[src], d, err
		}
	}
	if err := checkMerge(s, d, amount, limit); err != nil {
		return s, d, err
	}
	return applyMerge(ctx, st, op, s, d, amount)
}

func checkMerge(s, d Item, amount, limit int64) error {
	if err := CanStack(s, d); err != nil {
		return err
	}
	if s.Place.Location != d.Place.Location {
		if err := AllowedMove(s.Place.Location, d.Place.Location); err != nil {
			return err
		}
	}
	switch {
	case (s.Place.OwnerChar != d.Place.OwnerChar || s.Place.OwnerAccount != d.Place.OwnerAccount) && !ownerlessGround(s.Place):
		return fmt.Errorf("%w: stacks of different owners", ErrStackMismatch)
	case limit <= 0:
		return fmt.Errorf("%w: stack limit %d", ErrBadInput, limit)
	case amount < 1 || amount > s.Amount:
		return fmt.Errorf("%w: merge %d of %d", ErrSplitAmount, amount, s.Amount)
	case d.Amount+amount > limit:
		return fmt.Errorf("%w: %d + %d > %d", ErrStackLimit, d.Amount, amount, limit)
	}
	return nil
}

// ownerlessGround is a ground drop nobody owns yet: picking it up may merge
// it into the picker's stack, which gives it the picker as owner like a
// ground → bag move does (ISS-293, 总指挥 2026-12-10: pickup into an
// existing stack is Merge, not MergeIn).
func ownerlessGround(p Place) bool {
	return p.Location == LocGround && p.OwnerChar == 0 && p.OwnerAccount == 0
}

func applyMerge(ctx context.Context, st Store, op *Op, s, d Item, amount int64) (Item, Item, error) {
	ns, nd := s, d
	nd.Amount = d.Amount + amount
	nd.AcquiredAt = AcquiredAfter(s.Place, d.AcquiredAt, d.Place, op.Now) // pieces arriving from outside the holding
	ns.Amount = s.Amount - amount
	if ns.Amount == 0 {
		ns.Amount = s.Amount // the CHECK keeps amounts positive; the ledger shows 0
		ns.Place = Place{Location: LocConsumed, Slot: NoSlot, OwnerChar: s.Place.OwnerChar, OwnerAccount: s.Place.OwnerAccount}
	}
	if err := touchContainers(ctx, st, op.Now, s.ID, Place{Slot: NoSlot}, s.Place, d.Place); err != nil {
		return s, d, err
	}
	var err error
	if ns, err = update(ctx, st, ns, s.Version, op.Now); err != nil {
		return s, d, err
	}
	if nd, err = update(ctx, st, nd, d.Version, op.Now); err != nil {
		return s, d, err
	}
	sf, df := s.Place, d.Place
	if err := writeStep(ctx, st, op, step{itemID: s.ID, kind: evMerged, from: &sf, to: ns.Place,
		amountFrom: s.Amount, amountTo: s.Amount - amount}); err != nil {
		return s, d, err
	}
	if err := writeStep(ctx, st, op, step{itemID: d.ID, kind: evMerged, from: &df, to: df,
		amountFrom: d.Amount, amountTo: nd.Amount}); err != nil {
		return s, d, err
	}
	emitMoved(op, nd, sf, df, amount)
	return ns, nd, nil
}
