package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Simultaneous displacements (ISS-177, DEC-2026-154①): every landing of a
// step is computed on the state before any of them moved, then conflicts
// are settled by a side-free rule — the longer displacement first, then
// the seed-derived key — never by entity ID or input order.

const settleR = 500

func enemies(int, int) int64 { return settleR }

func settle(t *testing.T, ds []Dash) []geom.Pt {
	t.Helper()
	return SettleDashes(ds, enemies, nil)
}

// reversed runs SettleDashes on ds in reverse input order and maps the
// landings back: the result must not depend on the order of the input.
func reversed(t *testing.T, ds []Dash) []geom.Pt {
	t.Helper()
	rev := make([]Dash, len(ds))
	for i, d := range ds {
		rev[len(ds)-1-i] = d
	}
	got := settle(t, rev)
	out := make([]geom.Pt, len(got))
	for i, p := range got {
		out[len(got)-1-i] = p
	}
	return out
}

func pts(ps ...int64) []geom.Pt {
	out := make([]geom.Pt, 0, len(ps)/2)
	for i := 0; i+1 < len(ps); i += 2 {
		out = append(out, geom.Pt{X: ps[i], Y: ps[i+1]})
	}
	return out
}

func samePts(a, b []geom.Pt) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Head-on dashes that pass through each other: the longer one keeps its
// landing whatever the keys; the shorter stops where its path stays one
// body radius clear of the longer one's path (here: where it stood).
func TestSettleLongerDashWins(t *testing.T) {
	ds := []Dash{
		{From: geom.Pt{X: 5000}, To: geom.Pt{X: 2000}, Key: 1}, // 3 m
		{From: geom.Pt{}, To: geom.Pt{X: 4000}, Key: 9},        // 4 m
	}
	want := pts(4500, 0, 4000, 0)
	if got := settle(t, ds); !samePts(got, want) {
		t.Fatalf("landings %v, want %v", got, want)
	}
	if got := reversed(t, ds); !samePts(got, want) {
		t.Fatalf("reversed input: landings %v, want %v", got, want)
	}
}

// Equal displacements: the lower seed-derived key keeps its landing;
// swapping the keys swaps the outcome (mirror), whatever the input order.
func TestSettleTieByKey(t *testing.T) {
	a := Dash{From: geom.Pt{}, To: geom.Pt{X: 3000}, Key: 5}
	b := Dash{From: geom.Pt{X: 4000}, To: geom.Pt{X: 1000}, Key: 7}
	want := pts(3000, 0, 3500, 0)
	if got := settle(t, []Dash{a, b}); !samePts(got, want) {
		t.Fatalf("a's key lower: landings %v, want %v", got, want)
	}
	if got := reversed(t, []Dash{a, b}); !samePts(got, want) {
		t.Fatalf("a's key lower, reversed input: landings %v, want %v", got, want)
	}
	a.Key, b.Key = 7, 5
	want = pts(500, 0, 1000, 0)
	if got := settle(t, []Dash{a, b}); !samePts(got, want) {
		t.Fatalf("b's key lower: landings %v, want %v", got, want)
	}
	if got := reversed(t, []Dash{a, b}); !samePts(got, want) {
		t.Fatalf("b's key lower, reversed input: landings %v, want %v", got, want)
	}
}

// Landings that overlap without the paths crossing: the shorter dash stops
// one body radius short of the longer one's path.
func TestSettleOverlappingLandings(t *testing.T) {
	ds := []Dash{
		{From: geom.Pt{X: 2000, Y: 1000}, To: geom.Pt{X: 2000, Y: 200}, Key: 1}, // 0.8 m
		{From: geom.Pt{}, To: geom.Pt{X: 2000}, Key: 2},                         // 2 m
	}
	want := pts(2000, 500, 2000, 0)
	if got := settle(t, ds); !samePts(got, want) {
		t.Fatalf("landings %v, want %v", got, want)
	}
}

// Dashes whose paths stay a body radius apart, allies (not opposed) and
// dashes that do not move keep their own landings.
func TestSettleNoConflictKeepsLandings(t *testing.T) {
	apart := []Dash{
		{From: geom.Pt{}, To: geom.Pt{X: 4000}, Key: 2},
		{From: geom.Pt{Y: 600}, To: geom.Pt{X: 4000, Y: 600}, Key: 1},
	}
	if got := settle(t, apart); !samePts(got, pts(4000, 0, 4000, 600)) {
		t.Errorf("parallel paths 0.6 m apart: %v", got)
	}
	cross := []Dash{
		{From: geom.Pt{}, To: geom.Pt{X: 4000}, Key: 2},
		{From: geom.Pt{X: 5000}, To: geom.Pt{X: 1000}, Key: 1},
	}
	got := SettleDashes(cross, func(int, int) int64 { return 0 }, nil)
	if !samePts(got, pts(4000, 0, 1000, 0)) {
		t.Errorf("allies pass through each other: %v", got)
	}
	still := []Dash{
		{From: geom.Pt{}, To: geom.Pt{X: 4000}, Key: 2},
		{From: geom.Pt{X: 2000}, To: geom.Pt{X: 2000}, Key: 1},
	}
	if got := settle(t, still); !samePts(got, pts(4000, 0, 2000, 0)) {
		t.Errorf("a displacement that does not move blocks nothing: %v", got)
	}
}

// A shortened dash walks back to standable ground on the terrain (Land).
func TestSettleCutLandsOnGround(t *testing.T) {
	ds := []Dash{
		{From: geom.Pt{X: -3000}, To: geom.Pt{X: 4000}, Key: 1}, // 7 m
		{From: geom.Pt{X: 8000}, To: geom.Pt{X: 2000}, Key: 2},  // 6 m
	}
	g := wallGround{wall: 1 << 40, pitLo: 4200, pitHi: 4800}
	got := SettleDashes(ds, enemies, g)
	if want := pts(4000, 0, 4900, 0); !samePts(got, want) {
		t.Fatalf("landings %v, want %v: the cut at 4.5 m falls in the pit and walks back to 4.9 m", got, want)
	}
}
