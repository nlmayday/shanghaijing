package instance

import (
	"context"
	"fmt"
)

// markForOwner is the kernel's one test-mark entry (ISS-407, 总指挥
// 2026-12-31): an instance arriving in a test account's holding — created
// there, or moved there from another owner or from nobody — gets the test
// mark. The mark is only ever added: an instance already marked stays
// marked whoever holds it next. The owner's test mark comes from the
// store, which reads each account once per transaction.
func markForOwner(ctx context.Context, st Store, it Item, to Place) (Item, error) {
	if it.TestMarked() || (to.OwnerChar == 0 && to.OwnerAccount == 0) {
		return it, nil
	}
	test, err := st.OwnerIsTest(ctx, to)
	if err != nil {
		return it, fmt.Errorf("instance: test mark of owner %s: %w", owner(to), err)
	}
	it.TestMark = test
	return it, nil
}

// MarkedFor is it as it would be on arriving at to: test-marked when to's
// owner is a test account. Callers use it to pick a stack the arrival may
// merge into (CanStack compares test marks); the primitives apply the same
// rule themselves.
func MarkedFor(ctx context.Context, st Store, it Item, to Place) (Item, error) {
	return markForOwner(ctx, st, it, to)
}

// markOnOwnerChange applies markForOwner when a change gives the instance
// a different owner; a change inside the same holding reads nothing.
func markOnOwnerChange(ctx context.Context, st Store, it Item, from, to Place) (Item, error) {
	if from.OwnerChar == to.OwnerChar && from.OwnerAccount == to.OwnerAccount {
		return it, nil
	}
	return markForOwner(ctx, st, it, to)
}
