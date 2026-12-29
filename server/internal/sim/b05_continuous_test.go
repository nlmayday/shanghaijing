package sim

import (
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P2-F01 (ISS-182, DEC-2026-154②): CBT-B05's continuous metrics on the
// controller's interim definitions of 2026-12-30 — ① per duel pairing, the
// median of the winner's HP at the end ÷ its maximum HP; ② per class, the
// median kill time on the ruler monster ÷ the median over all open classes.
// Thresholds come from COMBAT-MATRIX-V1 b05.continuous.*; out of range is
// reported, never failed.

func TestMedianBPS(t *testing.T) {
	cases := []struct {
		in   []num.BPS
		want num.BPS
		ok   bool
	}{
		{nil, 0, false},
		{[]num.BPS{4200}, 4200, true},
		{[]num.BPS{9000, 1000, 5000}, 5000, true},
		{[]num.BPS{1000, 2001, 3000, 9000}, 2500, true}, // mean of the middle two, floored
		{[]num.BPS{0, 0}, 0, true},
	}
	for _, c := range cases {
		got, ok := medianBPS(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("medianBPS(%v) = %d, %v; want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	in := []num.BPS{3, 1, 2}
	medianBPS(in)
	if !reflect.DeepEqual(in, []num.BPS{3, 1, 2}) {
		t.Errorf("medianBPS reordered its input: %v", in)
	}
}

func TestRatioBPS(t *testing.T) {
	cases := []struct {
		n, d int64
		want num.BPS
		ok   bool
	}{
		{15_900, 22_800, 6973, true}, // floored
		{22_800, 22_800, 10_000, true},
		{30_000, 20_000, 15_000, true},
		{0, 20_000, 0, true},
		{1, 0, 0, false},
	}
	for _, c := range cases {
		got, ok := ratioBPS(c.n, c.d)
		if got != c.want || ok != c.ok {
			t.Errorf("ratioBPS(%d, %d) = %d, %v; want %d, %v", c.n, c.d, got, ok, c.want, c.ok)
		}
	}
}

// The ranges include both ends.
func TestClassifyRange(t *testing.T) {
	cases := []struct {
		v    num.BPS
		want rangeClass
	}{
		{999, rangeLow}, {1000, rangeIn}, {3500, rangeIn}, {6000, rangeIn}, {6001, rangeHigh},
	}
	for _, c := range cases {
		if got := classify(c.v, 1000, 6000); got != c.want {
			t.Errorf("classify(%d, 1000, 6000) = %s, want %s", c.v, got, c.want)
		}
	}
}

// The winner's share is its final HP over its maximum, floored; a run
// without a winner has none.
func TestWinnerHPShare(t *testing.T) {
	res := timeline.Result{WinnerSide: 1, Breakdown: []timeline.Breakdown{
		{CombatantID: "a", FinalHP: 0, HPMax: 10_000}, {CombatantID: "b", FinalHP: 3333, HPMax: 9999}}}
	if got, ok := winnerHPShare(res); !ok || got != 3333 {
		t.Errorf("side 1 wins with 3333/9999: %d, %v; want 3333 bps", got, ok)
	}
	res.WinnerSide = 0
	res.Breakdown[0].FinalHP = 10_000
	if got, ok := winnerHPShare(res); !ok || got != 10_000 {
		t.Errorf("side 0 wins at full HP: %d, %v", got, ok)
	}
	res.WinnerSide = -1
	if _, ok := winnerHPShare(res); ok {
		t.Error("a draw has a winner's share")
	}
}

// Kill-time ratios (ISS-393①: per manual): each manual's median over the
// median of the eight manual medians (mean of the middle two, floored).
func TestKillRatios(t *testing.T) {
	ids := []build.ManualID{"m1", "m2", "m3", "m4", "m5", "m6", "m7", "m8"}
	var medians []UnitKill
	for i, id := range ids {
		medians = append(medians, UnitKill{Manual: id, Median: num.Millis(10_000 * (i + 1))})
	}
	lines := bind.B05Continuous{KillRatioMin: 8500, KillRatioMax: 11500}
	got, overall := killRatios(medians, lines)
	if overall != 45_000 {
		t.Errorf("overall median %d, want 45000 (mean of 40 s and 50 s)", overall)
	}
	want := []num.BPS{2222, 4444, 6666, 8888, 11_111, 13_333, 15_555, 17_777}
	wantC := []rangeClass{rangeLow, rangeLow, rangeLow, rangeIn, rangeIn, rangeHigh, rangeHigh, rangeHigh}
	if len(got) != len(ids) {
		t.Fatalf("%d ratios, want %d", len(got), len(ids))
	}
	for i, k := range got {
		if k.Manual != ids[i] || k.Ratio != want[i] || k.Range != wantC[i] {
			t.Errorf("%s: ratio %d %s, want %s %d %s", k.Manual, k.Ratio, k.Range, ids[i], want[i], wantC[i])
		}
	}
	if medians[0].Ratio != 0 {
		t.Error("killRatios changed its input")
	}
}

// The kill-time units are every manual of every open class (a starter kit
// and manuals): the eight manuals of the formal configuration, each with
// its class.
func TestKillUnitsAreTheEightManuals(t *testing.T) {
	e := formalCombat(t)
	us := e.killUnits(nil)
	if len(us) != 8 {
		t.Fatalf("%d kill-time units %v, want the 8 manuals", len(us), us)
	}
	seen := map[build.ManualID]build.ClassID{}
	for _, u := range us {
		seen[u.Manual] = u.Class
	}
	for m, c := range map[build.ManualID]build.ClassID{"qmj_sha": "qmj", "qmj_qing": "qmj", "zyw_jin": "zyw", "zyw_xue": "zyw",
		"bcd_du": "bcd", "bcd_hui": "bcd", "wly_qi": "wly", "wly_feng": "wly"} {
		if seen[m] != c {
			t.Errorf("manual %s: class %q, want %s", m, seen[m], c)
		}
	}
	if got := e.killUnits([]build.ManualID{"bcd_hui", "qmj_sha"}); len(got) != 2 {
		t.Errorf("narrowed to two manuals: %v", got)
	}
}

// Pairs merge both orders of an unordered manual pair; mirrors are left out.
func TestPairKeyMergesOrders(t *testing.T) {
	if pairOf("G1", "MID", "zyw_jin", "bcd_du") != pairOf("G1", "MID", "bcd_du", "zyw_jin") {
		t.Error("the two orders of a pair have different keys")
	}
	if k := pairOf("G1", "MID", "zyw_jin", "bcd_du"); k.A != "bcd_du" || k.B != "zyw_jin" {
		t.Errorf("pair key %+v, want the smaller ID first", k)
	}
}

// Same seed, same numbers: the whole continuous run is deterministic.
func TestB05ContinuousDeterministic(t *testing.T) {
	e := formalCombat(t)
	opt := ContinuousOptions{Bands: []build.Band{"G1"}, Ends: []matrix.BandEnd{"MID"}, Manuals: []build.ManualID{"qmj_sha", "bcd_du"}}
	o := CombatOptions{Seed: 7, Seeds: 4}
	a, err := RunB05Continuous(e, o, opt)
	if err != nil {
		t.Fatal(err)
	}
	b, err := RunB05Continuous(e, o, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("two runs on seed 7 differ:\n%+v\n%+v", a, b)
	}
	if len(a.Pairs) != 1 || a.Pairs[0].Games != 8 || len(a.Kills) != 2 {
		t.Fatalf("result %+v: want one pair of 8 games (both orders × 4 seeds) and the two manuals' kill times", a)
	}
	for _, k := range a.Kills {
		if k.Runs != 4 || k.Median <= 0 {
			t.Errorf("manual %s: %d runs, median %d", k.Manual, k.Runs, k.Median)
		}
	}
	if a.Lines != e.Ruler.B05.Continuous {
		t.Errorf("lines %+v, want the configured %+v", a.Lines, e.Ruler.B05.Continuous)
	}
}
