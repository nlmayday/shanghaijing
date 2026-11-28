package sim

import (
	"math"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

func realmBundle(t *testing.T) bind.Bundle {
	t.Helper()
	b := formalBundle(t)
	if err := b.Err(bind.Realm); err != nil {
		t.Fatal(err)
	}
	return b
}

// P0-D12 测试先行 5 (06 §6 second table): pure online, 1.5 standard hours a
// day, reaches 化神圆满 (node 20, 140 standard hours) at P50 within one day
// of the design's 约 93 天; with offline meditation at its cap 约 70 天; with
// the monthly pass and offline the analytic realm.DaysToReach of the same
// configuration (约 58 天 in the design; the pass multiplier is not entered
// yet and binds to 1.0, so the configured value is 63).
func TestGrowthMatchesDesignDays(t *testing.T) {
	b := realmBundle(t)
	cases := []struct {
		mode GrowthMode
		want float64
	}{{ModeManual, 93}, {ModeOffline, 70}, {ModeOfflinePass, 0}}
	for _, c := range cases {
		arr, err := GrowthArrivals(GrowthInput{Realm: b.Realm.Params, Seed: 5, Characters: 400}, GrowthScenario{DailyMilliHours: 1500, Mode: c.mode})
		if err != nil {
			t.Fatal(err)
		}
		last := arr[len(arr)-1]
		if c.want == 0 {
			d, err := analyticDays(b.Realm.Params, GrowthScenario{DailyMilliHours: 1500, Mode: c.mode}, last.DesignStdMH)
			if err != nil {
				t.Fatal(err)
			}
			c.want, _ = strconv.ParseFloat(d, 64)
		}
		if last.Node != 20 || math.Abs(last.P50-c.want) > 1 {
			t.Errorf("%s: node %d P50 %.2f days, want %v ± 1", c.mode, last.Node, last.P50, c.want)
		}
		if !(last.P10 <= last.P50 && last.P50 <= last.P90) {
			t.Errorf("%s: percentiles %+v", c.mode, last)
		}
	}
}

// Auto battle is slower than manual for the same hours; catchup is faster.
func TestGrowthModesOrder(t *testing.T) {
	b := realmBundle(t)
	p50 := func(m GrowthMode) float64 {
		arr, err := GrowthArrivals(GrowthInput{Realm: b.Realm.Params, Seed: 5, Characters: 200}, GrowthScenario{DailyMilliHours: 2000, Mode: m})
		if err != nil {
			t.Fatal(err)
		}
		return arr[len(arr)-1].P50
	}
	manual, auto, catchup := p50(ModeManual), p50(ModeAuto), p50(ModeCatchup)
	if !(auto > manual && catchup < manual) {
		t.Errorf("P50 manual %.1f auto %.1f catchup %.1f", manual, auto, catchup)
	}
}

func TestGrowthReport(t *testing.T) {
	b := realmBundle(t)
	rep, err := Growth(GrowthInput{Realm: b.Realm.Params, Seed: 5, Characters: 300, Gaps: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	sum := sectionByTitle(t, rep, "化神圆满（节点 20）到达天数")
	if len(sum.Rows) != len(GrowthDailyHours)*len(AllGrowthModes) {
		t.Errorf("%d summary rows", len(sum.Rows))
	}
	if len(rep.Notes) < 4 {
		t.Errorf("binding gaps not listed: %v", rep.Notes)
	}
	got, err := strconv.ParseFloat(cell(t, sum, "1.5h manual", "p50_days"), 64)
	if err != nil || math.Abs(got-93) > 1 {
		t.Errorf("1.5h manual P50 %v %v", got, err)
	}
}
