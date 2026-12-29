package sim

import (
	"os"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func TestFirstHitAt(t *testing.T) {
	dmg := combat.HitResult{Final: 10}
	evs := []timeline.Event{
		{At: 100, Kind: timeline.EventCast, Source: "a"},
		{At: 300, Kind: timeline.EventHit, Source: "m1", Hit: dmg},
		{At: 400, Kind: timeline.EventHit, Source: "a"}, // no damage
		{At: 700, Kind: timeline.EventHit, Source: "a", Hit: dmg},
		{At: 900, Kind: timeline.EventHit, Source: "a", Hit: dmg},
	}
	if at, ok := firstHitAt(evs, "a"); !ok || at != 700 {
		t.Fatalf("first hit %d %v, want 700", at, ok)
	}
	if _, ok := firstHitAt(evs[:3], "a"); ok {
		t.Fatal("no damaging hit: want not found")
	}
}

func TestFightOf(t *testing.T) {
	res := timeline.Result{EndReason: timeline.EndKill, Duration: 30_700,
		Events: []timeline.Event{{At: 700, Kind: timeline.EventHit, Source: ttkPlayer, Hit: combat.HitResult{Final: 1}}}}
	f := fightOf(res, ttkClass{Class: "qmj", Manual: "m"}, 9)
	if f.FirstHit != 700 || f.End != 30_700 || f.Duration != 30_000 || !f.Killed || f.Seed != 9 || f.Class != "qmj" {
		t.Fatalf("fight %+v", f)
	}
	res.EndReason = timeline.EndTimeout
	if fightOf(res, ttkClass{}, 0).Killed {
		t.Fatal("timeout counted as kill")
	}
}

func TestMedianMillis(t *testing.T) {
	for _, c := range []struct {
		in   []num.Millis
		want num.Millis
	}{
		{nil, 0},
		{[]num.Millis{5}, 5},
		{[]num.Millis{9, 1, 5}, 5},
		{[]num.Millis{4, 1, 3, 2}, 2}, // (2+3)/2 floored
		{[]num.Millis{10, 40, 20, 30}, 25},
	} {
		if got := medianMillis(c.in); got != c.want {
			t.Errorf("median %v = %d, want %d", c.in, got, c.want)
		}
	}
}

// ISS-375: the 10 §2.1 hit utilisation as a periodic pause. 7500 bps of an
// 8000 ms period leaves 6000 ms of casting, then 2000 ms paused.
func TestNewDowntime(t *testing.T) {
	d, err := newDowntime(7500, 8000, 50)
	if err != nil || d.Period != 8000 || d.Off != 2000 {
		t.Fatalf("downtime %+v %v, want period 8000 off 2000", d, err)
	}
	if d, err := newDowntime(10000, 8000, 50); err != nil || d.Off != 0 {
		t.Fatalf("full utilisation %+v %v, want no pause", d, err)
	}
	for _, c := range []struct {
		util         num.BPS
		period, step num.Millis
	}{
		{0, 8000, 50},     // never casts
		{10001, 8000, 50}, // above 1
		{7500, 0, 50},     // no period
		{7500, 8010, 50},  // period off the step
		{7300, 8000, 50},  // pause 2160 ms off the step
		{7500, 8000, 0},   // no step
	} {
		if _, err := newDowntime(c.util, c.period, c.step); err == nil {
			t.Errorf("newDowntime(%d, %d, %d): want an error", c.util, c.period, c.step)
		}
	}
}

func TestDowntimePaused(t *testing.T) {
	d := downtime{Period: 8000, Off: 2000}
	for at, want := range map[num.Millis]bool{
		0: false, 5950: false, 6000: true, 7950: true, 8000: false, 13999: false, 14000: true, 16000: false,
	} {
		if got := d.Paused(at); got != want {
			t.Errorf("Paused(%d) = %v, want %v", at, got, want)
		}
	}
	if (downtime{Period: 8000}).Paused(7000) {
		t.Error("no pause: never paused")
	}
	held, run := d.intent(timeline.View{At: 7000}), d.intent(timeline.View{At: 1000})
	if !held.HoldCasts || held.Kind != timeline.MoveStop || run.HoldCasts || run.Kind != timeline.MoveApproach {
		t.Fatalf("intents paused %+v, casting %+v", held, run)
	}
}

// The pause period is the longest cooldown among the monster's skills
// (m104: N01 and E01 8000 ms).
func TestLongestCooldown(t *testing.T) {
	e := formalCombat(t)
	got, err := e.longestCooldown([]string{"n01_slash_m104", "e01_m104"})
	if err != nil || got != 8000 {
		t.Fatalf("longest cooldown %d %v, want 8000", got, err)
	}
	if _, err := e.longestCooldown([]string{"no_such_skill"}); err == nil {
		t.Fatal("unknown skill: want an error")
	}
}

// TestA10EliteFightMeasure is the P2-A10 completion measurement: the elite
// m104 at its spawn node 2 (spawn_groups qingqiu_elite) against the G1
// ruler (23 §6, the standard build of 10 §2) at node 2, ten seeds per
// class, timed first hit to kill; target 10 §2 elite 20–45 s
// (COMBAT-MATRIX-V1 ttk.elite.*). Report only, off by default:
//
//	SHJ_A10_MEASURE=1 go test ./internal/sim -run TestA10EliteFightMeasure -v -count=1
func TestA10EliteFightMeasure(t *testing.T) {
	if os.Getenv("SHJ_A10_MEASURE") == "" {
		t.Skip("measurement: set SHJ_A10_MEASURE=1")
	}
	const (
		monster = "m104"
		node    = build.Node(2)
		seeds   = 10
	)
	e := formalCombat(t)
	target := e.ttk.Targets["ELITE"]
	t.Logf("config %s; target %s–%s s", e.Bundle.ConfigHash, s2(target[0]), s2(target[1]))
	for _, mode := range []FightMode{FightStanding, FightNear, FightUptime} {
		fs, err := EliteFights(e, monster, node, node, mode, CombatOptions{Seed: 1, Seeds: seeds})
		if err != nil {
			t.Fatal(err)
		}
		logFights(t, mode, fs, seeds, target)
	}
}

func logFights(t *testing.T, mode FightMode, fs []EliteFight, seeds int, target [2]num.Millis) {
	t.Helper()
	t.Logf("== mode %s", mode)
	by := map[build.ClassID][]num.Millis{}
	var order []build.ClassID
	for i, f := range fs {
		if len(by[f.Class]) == 0 {
			order = append(order, f.Class)
		}
		by[f.Class] = append(by[f.Class], f.Duration)
		t.Logf("%s %s run %d seed %d: first hit %s s, end %s s, duration %s s, killed %v",
			f.Class, f.Manual, i%seeds+1, f.Seed, s2(f.FirstHit), s2(f.End), s2(f.Duration), f.Killed)
	}
	for _, c := range order {
		m := medianMillis(by[c])
		t.Logf("%s median %s s (%s)", c, s2(m), ttkVerdict(m, target))
	}
}
