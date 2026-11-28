package sim

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// DEC-2026-095 (23 §3): G2 needs real set pieces (2 under 095, 1 since
// DEC-2026-097), G3 at least 4; the rest may be equivalent pieces. G2 has no aptitude condition; G3
// holds only loose key-slot pieces to 1.20.

// condSetChar gives a class-0 character real pieces of its class set on the
// first `real` set slots and equivalent loose bao pieces on the next `eq`.
func condSetChar(t *testing.T, cw *condWorld, real, eq int) *condChar {
	t.Helper()
	ch := cw.newCondChar(0)
	set, slots := classSet(t, cw.p)
	if len(slots) < real+eq {
		t.Fatalf("class set has %d slots, need %d", len(slots), real+eq)
	}
	bao, top := baoIndex(t, cw.p), int8(len(cw.aptCum))
	for i, s := range slots[:real+eq] {
		o := gradOutcome{slot: s, class: 0, grade: bao, set: -1, unique: -1}
		if i < real {
			o.set = set
		}
		ch.add(o, top, 3, i >= real)
	}
	return ch
}

func TestDEC095CondRealSetPieces(t *testing.T) {
	cases := []struct {
		band     build.Band
		real, eq int
		want     bool
	}{
		{build.BandG2, 0, 4, false},
		{build.BandG2, 1, 3, true},
		{build.BandG3, 3, 3, false},
		{build.BandG3, 4, 2, true},
	}
	for _, c := range cases {
		cw := condWorldFor(t, c.band)
		if got := condSetChar(t, cw, c.real, c.eq).feasible(CondSet); got != c.want {
			t.Errorf("%s %d real + %d equivalent: set condition %v, want %v", c.band, c.real, c.eq, got, c.want)
		}
	}
}

// G2 has no aptitude floor on any slot; G3 only on the four key slots.
func TestDEC095CondAptitudeFloors(t *testing.T) {
	g2 := condWorldFor(t, build.BandG2)
	for si, s := range g2.p.Slots {
		if g2.req[si] != 0 {
			t.Errorf("G2 slot %s needs aptitude level %d", s.Slot, g2.req[si])
		}
	}
	g3 := condWorldFor(t, build.BandG3)
	if len(g3.aptCum) != 1 {
		t.Errorf("G3 has %d aptitude levels, want 1 (key slots 1.20)", len(g3.aptCum))
	}
	for si, s := range g3.p.Slots {
		key := slices.Contains(g3.cb.KeySlots, s.Slot)
		if key != (g3.req[si] > 0) {
			t.Errorf("G3 slot %s (key %v) needs aptitude level %d", s.Slot, key, g3.req[si])
		}
	}
}

// The graduation model: four equivalent pieces do not meet the G2 set
// target; one real set piece and three equivalent pieces do (DEC-2026-097).
func TestDEC095GradRealSetPieces(t *testing.T) {
	in := gradInput(t, 10)
	bd, err := in.band(build.BandG2)
	if err != nil {
		t.Fatal(err)
	}
	w, err := newGradWorld(in, BaseGradScenario(), GradTarget{Band: build.BandG2, Realm: bd.JudgeRealm, Kind: TargetSet})
	if err != nil {
		t.Fatal(err)
	}
	set, slots := classSet(t, w.p)
	bao := baoIndex(t, w.p)
	for _, real := range []int{0, 1} {
		ch := w.newChar(0)
		for i, s := range slots[:4] {
			o := gradOutcome{slot: s, class: 0, grade: bao, set: -1, unique: -1}
			if i < real {
				o.set = set
			}
			ch.offer(o, 1, srcElite)
		}
		if ok, _ := ch.done(); ok != (real >= 1) {
			t.Errorf("G2 %d real + %d equivalent: set target %v", real, 4-real, ok)
		}
	}
}
