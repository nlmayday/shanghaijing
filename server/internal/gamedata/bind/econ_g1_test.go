package bind

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

// DEC-2026-087: G1 P50 is computed by econ.G1P50 from the realm stays
// (master §5) and the ECO-CYCLE-V1 share and clamp; P90 = P50 × p90_factor.
// COMBAT-GRADUATION-TARGET-V1's g1.<realm>.p50/p90 (2/3/6/8/8 hours) only
// cross-check the result, they are not an input.
func TestG1P50ComputedMatchesGraduationTargets(t *testing.T) {
	snap := formalSnapshot(t)
	b := Bind(snap)
	if err := b.Err(Econ); err != nil {
		t.Fatalf("econ: %v", err)
	}
	for _, g := range b.Gaps[Econ] {
		if strings.Contains(g, "G1") {
			t.Errorf("G1 gap still recorded: %s", g)
		}
	}
	p := b.Econ.Params
	if p.Cycle.G1StayShare != 2500 || p.Cycle.G1Min != 2000 || p.Cycle.G1Max != 8000 {
		t.Fatalf("G1 share %d clamp %d–%d mh, want 2500, 2000–8000", p.Cycle.G1StayShare, p.Cycle.G1Min, p.Cycle.G1Max)
	}
	ps, ok := snap.ParamSet(graduationSet)
	if !ok {
		t.Fatal("graduation targets missing")
	}
	targets, err := econ.GraduationTargets(p)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, tg := range targets {
		if tg.Band != "G1" {
			continue
		}
		n++
		key := "g1." + string(tg.Realm) + "."
		p50, _ := ps.Params[key+"p50"].Value.(int64)
		p90, _ := ps.Params[key+"p90"].Value.(int64)
		if tg.P50 != p50*1000/60 || tg.P90 != p90*1000/60 {
			t.Errorf("%s G1 P50/P90 = %d/%d mh, want %d/%d min from %s", tg.Realm, tg.P50, tg.P90, p50, p90, graduationSet)
		}
	}
	if n != 5 {
		t.Errorf("%d G1 targets, want 5", n)
	}
}
