package main

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

func castSession() *session {
	st := targetFixture()
	st.pos = geom.Pt{X: 30000, Y: 25000} // on top of monster 21
	return &session{st: *st, pendingCast: map[uint32]time.Time{}, castReq: map[string]uint32{}, stats: newStats()}
}

// brain.attack sends nothing (the nil connection would panic) at a target
// that is missing, dead or already refused, and clears the brain's target.
func TestBrainAttackSkipsBadTargets(t *testing.T) {
	cases := map[string]func(s *session) uint64{
		"missing": func(s *session) uint64 { return 99 },
		"dead":    func(s *session) uint64 { s.st.entities[21].alive = false; return 21 },
		"dropped": func(s *session) uint64 { s.st.dropTarget(21); return 21 },
	}
	for name, setup := range cases {
		s := castSession()
		id := setup(s)
		b := &brain{target: id}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: brain.attack cast at a bad target (%v)", name, r)
				}
			}()
			b.attack(s, id)
		}()
		if len(s.pendingCast) != 0 {
			t.Errorf("%s: pending casts = %d, want 0", name, len(s.pendingCast))
		}
		if b.target != 0 {
			t.Errorf("%s: target = %d, want cleared", name, b.target)
		}
	}
}

// A target just outside the safety reach is not cast at either: the
// caller walks closer first.
func TestBrainAttackHoldsOutsideReach(t *testing.T) {
	s := castSession()
	s.st.pos = geom.Pt{X: 30000 - (s.st.basicRange - castRangeMarginMm + 1), Y: 25000}
	b := &brain{target: 21}
	b.attack(s, 21) // would panic on the nil connection if it cast
	if len(s.pendingCast) != 0 {
		t.Fatalf("pending casts = %d, want 0", len(s.pendingCast))
	}
	if b.target != 21 {
		t.Fatalf("target = %d, an out-of-reach target stays the target", b.target)
	}
}

// withinCastReach decides at the boundary: the range minus the margin is
// still close enough, one mm more is not; an unknown range never blocks.
func TestWithinCastReachBoundary(t *testing.T) {
	const rng = 2500
	reach := int64(rng - castRangeMarginMm)
	self := geom.Pt{X: 0, Y: 0}
	for _, c := range []struct {
		d    int64
		want bool
	}{{0, true}, {reach - 1, true}, {reach, true}, {reach + 1, false}, {rng, false}, {rng + 1, false}} {
		if got := withinCastReach(self, geom.Pt{X: c.d, Y: 0}, rng); got != c.want {
			t.Errorf("dist %d: got %v, want %v", c.d, got, c.want)
		}
	}
	if !withinCastReach(self, geom.Pt{X: 1 << 20}, 0) {
		t.Error("unknown range (0) must not block")
	}
	if !withinCastReach(self, geom.Pt{}, castRangeMarginMm/2) {
		t.Error("a range below the margin still allows point blank")
	}
}
