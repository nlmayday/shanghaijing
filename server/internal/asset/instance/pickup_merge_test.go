package instance

import (
	"errors"
	"testing"
)

// Picking a ground stack up into an existing bag stack is a Merge (ISS-293,
// 总指挥 2026-12-10): the ownerless ground stack is consumed into the
// picker's stack, two MERGED ledger rows, no merged_in event. A ground
// stack owned by someone, or a bag stack merged into another owner's
// stack, stays a transfer and is refused.
func TestMergeGroundStackIntoBag(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(80, 4, 0), nil)
	ground := memStack(81, 3, 0)
	ground.Place = AtRef(LocGround, 501, 0)
	mustCreate(t, m, ground, nil)
	op := memOp("cmd:pick")
	s, d, err := Merge(ctx, m, op, 81, 0, 80, 0, 3, 99)
	if err != nil || d.Amount != 7 || s.Place.Location != LocConsumed {
		t.Fatalf("merge %+v %+v %v", s, d, err)
	}
	for _, e := range op.Events() {
		if e.Name == EventMergedIn {
			t.Error("pickup merge emitted merged_in")
		}
	}
	owned := memStack(82, 3, 0)
	owned.Place = AtRef(LocGround, 502, 8)
	mustCreate(t, m, owned, nil)
	if _, _, err := Merge(ctx, m, memOp("cmd:pick2"), 82, 0, 80, 1, 3, 99); !errors.Is(err, ErrStackMismatch) {
		t.Errorf("owned ground stack: %v", err)
	}
}
