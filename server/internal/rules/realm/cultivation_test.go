package realm

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Master table §11 "五境界修为闭合": each of the 19 segments divided by the
// standard speed of the current node's realm gives the table hours; the sum
// is 140 hours and the per-realm stays match master table §5.
func TestCultivationClosure(t *testing.T) {
	p := loadParams(t)
	var cum int64
	stays := map[build.RealmID]int64{}
	segments := 0
	for _, r := range readRows(t, "closure.txt") {
		switch r[0] {
		case "segment":
			node := build.Node(atoi(t, r[1]))
			mh, err := StdMilliHoursToNext(p, node)
			if err != nil {
				t.Fatalf("node %d: %v", node, err)
			}
			if mh != atoi(t, r[2]) {
				t.Errorf("node %d: %d milli-hours, want %s", node, mh, r[2])
			}
			cum += mh
			if cum != atoi(t, r[3]) {
				t.Errorf("node %d: cumulative %d, want %s", node, cum, r[3])
			}
			realm, _ := RealmOf(p, node)
			stays[realm] += mh
			segments++
		case "stay":
			defer func(realm build.RealmID, want int64) {
				if stays[realm] != want {
					t.Errorf("realm %s stay %d, want %d", realm, stays[realm], want)
				}
			}(build.RealmID(r[1]), atoi(t, r[2]))
		}
	}
	if segments != 19 || cum != 140000 {
		t.Errorf("segments %d cumulative %d", segments, cum)
	}
	if _, err := StdMilliHoursToNext(p, 20); err == nil {
		t.Error("node 20 has no next node")
	}
}

// 150 normal kills give 75% of the standard speed, one case per realm.
func TestNormalKillsAreSeventyFivePercent(t *testing.T) {
	p := loadParams(t)
	want := map[build.RealmID]int64{"lianqi": 1500, "zhuji": 3000, "jindan": 6000, "yuanying": 12000, "huashen": 24000}
	for _, r := range p.Realms {
		got := r.NormalKillCultivation * p.Cultivation.KillsPerStdHour
		share, _ := p.Cultivation.NormalKillShare.Apply(r.StdCultivationPerHour, num.Floor)
		if got != want[r.Realm] || got != share {
			t.Errorf("realm %s: 150 kills %d, 75%% of speed %d, want %d", r.Realm, got, share, want[r.Realm])
		}
	}
	broken := cloneParams(p)
	broken.Realms[2].NormalKillCultivation = 41
	if err := broken.Validate(); err == nil {
		t.Error("Validate should reject a realm whose 150 kills are not 75%")
	}
}

func TestCatchupBonus(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		median, node build.Node
		want         num.BPS
	}{
		{10, 10, 0}, {10, 9, 0}, {10, 8, 2000}, {10, 7, 3000},
		{15, 1, 10000}, {20, 5, 10000}, {5, 10, 0}, {12, 2, 10000}, {12, 3, 9000},
	}
	for _, c := range cases {
		if got := CatchupBonus(p, c.median, c.node); got != c.want {
			t.Errorf("CatchupBonus(median %d, node %d) = %d, want %d", c.median, c.node, got, c.want)
		}
	}
}

func entryMap(es []Entry) map[AccountID]int64 {
	m := map[AccountID]int64{}
	for _, e := range es {
		m[e.Account] += e.Amount
	}
	return m
}

// Kill and quest cultivation = base × (1 + catchup) × pass; the three
// multiplier zones are booked to separate accounts (PROG-B04 formula part).
func TestKillCultivationMultiplierZones(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		name    string
		in      KillInput
		total   int64
		entries map[AccountID]int64
	}{
		{"plain kill", KillInput{Source: SourceKill, Base: 160}, 160, map[AccountID]int64{"CULT-NORMAL": 160}},
		{"catchup 30%", KillInput{Source: SourceKill, Base: 160, Catchup: 3000}, 208,
			map[AccountID]int64{"CULT-NORMAL": 160, "CULT-CATCHUP": 48}},
		{"pass only", KillInput{Source: SourceKill, Base: 160, PassActive: true}, 176,
			map[AccountID]int64{"CULT-NORMAL": 160, "CULT-PASS": 16}},
		{"catchup and pass", KillInput{Source: SourceQuest, Base: 1000, Catchup: 2000, PassActive: true}, 1320,
			map[AccountID]int64{"CULT-QUEST": 1000, "CULT-CATCHUP": 200, "CULT-PASS": 120}},
		{"floor per zone", KillInput{Source: SourceKill, Base: 10, Catchup: 1000, PassActive: true}, 12,
			map[AccountID]int64{"CULT-NORMAL": 10, "CULT-CATCHUP": 1, "CULT-PASS": 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := KillCultivation(p, c.in)
			if err != nil {
				t.Fatal(err)
			}
			if r.Total != c.total {
				t.Errorf("total %d, want %d", r.Total, c.total)
			}
			got := entryMap(r.Entries)
			if len(got) != len(c.entries) {
				t.Errorf("entries %v, want %v", got, c.entries)
			}
			var sum int64
			for k, v := range c.entries {
				if got[k] != v {
					t.Errorf("account %s = %d, want %d", k, got[k], v)
				}
			}
			for _, v := range got {
				sum += v
			}
			if sum != r.Total {
				t.Errorf("entries sum %d != total %d", sum, r.Total)
			}
			if r.FormulaVersion == "" {
				t.Error("missing formula version")
			}
		})
	}
}

// Catchup and the pass never apply to meditation or offline.
func TestCatchupAndPassRejectMeditationAndOffline(t *testing.T) {
	p := loadParams(t)
	for _, src := range []CultivationSource{SourceMeditation, SourceOffline, SourceAuto, ""} {
		if _, err := KillCultivation(p, KillInput{Source: src, Base: 100, Catchup: 5000, PassActive: true}); err == nil {
			t.Errorf("source %q accepted multiplier zones", src)
		}
	}
	if _, err := KillCultivation(p, KillInput{Source: SourceKill, Base: -1}); err == nil {
		t.Error("negative base accepted")
	}
	if _, err := KillCultivation(p, KillInput{Source: SourceKill, Base: 1, Catchup: 10001}); err == nil {
		t.Error("catchup above cap accepted")
	}
}

func calendar(t *testing.T) clock.Calendar {
	t.Helper()
	c, err := clock.LoadCalendar(clock.DefaultZone)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func at(t *testing.T, c clock.Calendar, s string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04", s, c.Location())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Offline meditation (PROG-B02 formula part): 15% of standard speed; account
// cap per business day; pass raises it; a session across 05:00 splits.
func TestOfflineAccrual(t *testing.T) {
	p := loadParams(t)
	cal := calendar(t)
	day1 := cal.Day(at(t, cal, "2026-12-01 12:00"))
	day2 := cal.Day(at(t, cal, "2026-12-02 12:00"))

	t.Run("short session below cap", func(t *testing.T) {
		// 2 h offline × 15% = 0.3 std h; zhuji speed 4000 → 1200.
		r, err := OfflineAccrual(p, OfflineInput{Calendar: cal, Start: at(t, cal, "2026-12-01 10:00"),
			End: at(t, cal, "2026-12-01 12:00"), StdPerHour: 4000})
		if err != nil {
			t.Fatal(err)
		}
		if r.Cultivation != 1200 || len(r.Days) != 1 || r.Days[0].CreditedStd != 1080000 || r.Account != "CULT-OFFLINE" {
			t.Errorf("result %+v", r)
		}
	})
	t.Run("capped at half an hour per day", func(t *testing.T) {
		r, _ := OfflineAccrual(p, OfflineInput{Calendar: cal, Start: at(t, cal, "2026-12-01 06:00"),
			End: at(t, cal, "2026-12-01 20:00"), StdPerHour: 2000})
		if r.Cultivation != 1000 || r.Days[0].CreditedStd != 1800000 {
			t.Errorf("result %+v", r)
		}
	})
	t.Run("account cap shared by characters", func(t *testing.T) {
		used := map[clock.BusinessDay]num.Millis{day1: 1500000}
		r, _ := OfflineAccrual(p, OfflineInput{Calendar: cal, Start: at(t, cal, "2026-12-01 06:00"),
			End: at(t, cal, "2026-12-01 20:00"), StdPerHour: 2000, Used: used})
		if r.Days[0].CreditedStd != 300000 || r.Cultivation != 166 {
			t.Errorf("result %+v", r)
		}
		if used[day1] != 1500000 {
			t.Error("input map mutated")
		}
	})
	t.Run("pass raises the cap", func(t *testing.T) {
		r, _ := OfflineAccrual(p, OfflineInput{Calendar: cal, Start: at(t, cal, "2026-12-01 06:00"),
			End: at(t, cal, "2026-12-01 23:00"), StdPerHour: 2000, PassExpiresAt: at(t, cal, "2027-01-01 00:00")})
		if r.Days[0].CreditedStd != 2700000 || r.Cultivation != 1500 {
			t.Errorf("result %+v", r)
		}
	})
	t.Run("pass expiring mid-session stops the raise", func(t *testing.T) {
		// 06:00–10:00 under pass: 4h × 15% = 0.6h (cap 0.75); after 10:00 the cap
		// is 0.5 and is already exceeded, so nothing more.
		r, _ := OfflineAccrual(p, OfflineInput{Calendar: cal, Start: at(t, cal, "2026-12-01 06:00"),
			End: at(t, cal, "2026-12-01 23:00"), StdPerHour: 2000, PassExpiresAt: at(t, cal, "2026-12-01 10:00")})
		if r.Days[0].CreditedStd != 2160000 {
			t.Errorf("result %+v", r)
		}
	})
	t.Run("session across 05:00 splits into two days", func(t *testing.T) {
		r, err := OfflineAccrual(p, OfflineInput{Calendar: cal, Start: at(t, cal, "2026-12-01 20:00"),
			End: at(t, cal, "2026-12-02 12:00"), StdPerHour: 2000})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Days) != 2 || r.Days[0].Day != day1 || r.Days[1].Day != day2 {
			t.Fatalf("days %+v", r.Days)
		}
		// day1: 20:00–05:00 = 9h → 1.35h → capped 0.5h; day2: 05:00–12:00 = 7h → capped 0.5h.
		if r.Days[0].CreditedStd != 1800000 || r.Days[1].CreditedStd != 1800000 || r.Cultivation != 2000 {
			t.Errorf("result %+v", r)
		}
	})
	t.Run("rejects reversed interval", func(t *testing.T) {
		if _, err := OfflineAccrual(p, OfflineInput{Calendar: cal, Start: at(t, cal, "2026-12-01 20:00"),
			End: at(t, cal, "2026-12-01 10:00"), StdPerHour: 2000}); err == nil {
			t.Error("accepted")
		}
	})
}

// Auto battle (PROG-B01 formula part): three conversion ratios, an account
// budget per business day charged in fixed ticks, and the daily equipment
// draw carry that does not cross days.
func TestAutoBattle(t *testing.T) {
	p := loadParams(t)
	cal := calendar(t)
	now := at(t, cal, "2026-12-01 12:00")

	t.Run("ratios", func(t *testing.T) {
		y, err := AutoBattleYield(p, cal, AutoBattleState{}, now, ManualYield{Cultivation: 160, SpiritStone: 20, Materials: 10, EquipDraws: 4})
		if err != nil {
			t.Fatal(err)
		}
		if y.Cultivation != 80 || y.SpiritStone != 8 || y.Materials != 4 || y.EquipDraws != 1 || y.State.EquipCarry != 0 || y.Account != "CULT-AUTO" {
			t.Errorf("yield %+v", y)
		}
	})
	t.Run("equipment carry accumulates within a day", func(t *testing.T) {
		st := AutoBattleState{}
		draws := int64(0)
		for i := 0; i < 7; i++ {
			y, err := AutoBattleYield(p, cal, st, now, ManualYield{EquipDraws: 1})
			if err != nil {
				t.Fatal(err)
			}
			draws += y.EquipDraws
			st = y.State
		}
		if draws != 1 || st.EquipCarry != 7500 {
			t.Errorf("draws %d carry %d", draws, st.EquipCarry)
		}
		// Next business day: the carry is dropped.
		y, _ := AutoBattleYield(p, cal, st, at(t, cal, "2026-12-02 06:00"), ManualYield{EquipDraws: 1})
		if y.EquipDraws != 0 || y.State.EquipCarry != 2500 {
			t.Errorf("after day change: %+v", y)
		}
	})
	t.Run("budget charged in ticks", func(t *testing.T) {
		st := AutoBattleState{}
		ticks := 0
		for {
			next, ok, err := AutoBattleTick(p, cal, st, now)
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			st = next
			ticks++
			if ticks > 10000 {
				t.Fatal("budget never runs out")
			}
		}
		if ticks != 540 || st.Used != 5400000 {
			t.Errorf("ticks %d used %d", ticks, st.Used)
		}
		// 04:59 next morning is still the same business day.
		if _, ok, _ := AutoBattleTick(p, cal, st, at(t, cal, "2026-12-02 04:59")); ok {
			t.Error("budget refilled before 05:00")
		}
		next, ok, _ := AutoBattleTick(p, cal, st, at(t, cal, "2026-12-02 05:00"))
		if !ok || next.Used != 10000 {
			t.Errorf("new day: ok %v state %+v", ok, next)
		}
	})
}

// Manual switch fee = 15 minutes of standard normal grinding stone for the
// current realm; first trial and first switch after each breakthrough are
// free; 30-minute cooldown.
func TestManualSwitchCost(t *testing.T) {
	p := loadParams(t)
	cal := calendar(t)
	now := at(t, cal, "2026-12-01 12:00")

	r, err := ManualSwitchCost(p, SwitchState{}, 3, now)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Free || r.Cost != 0 || !r.State.TrialUsed {
		t.Errorf("first trial: %+v", r)
	}
	st := r.State
	if r2, _ := ManualSwitchCost(p, st, 3, now.Add(10*time.Minute)); r2.RejectReason == "" {
		t.Error("cooldown not enforced")
	}
	r3, _ := ManualSwitchCost(p, st, 3, now.Add(30*time.Minute))
	if r3.Free || r3.Cost != 150 || r3.RejectReason != "" {
		t.Errorf("paid lianqi switch: %+v", r3)
	}
	// After breaking through to zhuji, the first switch is free, the next costs ceil(150×√2)=213.
	r4, _ := ManualSwitchCost(p, r3.State, 5, now.Add(2*time.Hour))
	if !r4.Free || r4.Cost != 0 {
		t.Errorf("first after breakthrough: %+v", r4)
	}
	r5, _ := ManualSwitchCost(p, r4.State, 6, now.Add(3*time.Hour))
	if r5.Free || r5.Cost != 213 {
		t.Errorf("paid zhuji switch: %+v", r5)
	}
	wantCost := map[build.Node]int64{9: 300, 13: 425, 17: 600}
	for node, want := range wantCost {
		st := SwitchState{TrialUsed: true, FreeUsedRealm: mustRealm(t, p, node)}
		r, _ := ManualSwitchCost(p, st, node, now)
		if r.Cost != want {
			t.Errorf("node %d cost %d, want %d", node, r.Cost, want)
		}
	}
}

func mustRealm(t *testing.T, p Params, node build.Node) build.RealmID {
	t.Helper()
	r, err := RealmOf(p, node)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// 1.5 standard hours a day: days to reach 化神初期 (90 h) and 化神圆满
// (140 h) under three modes stay within one day of 02_requirements/06 §6.
func TestDaysToReach(t *testing.T) {
	p := loadParams(t)
	for _, r := range readRows(t, "closure.txt") {
		if r[0] != "days" {
			continue
		}
		plan := DailyPlan{OnlineMilliHours: 1500, Offline: r[1] != "online", Pass: r[1] == "pass"}
		got, err := DaysToReach(p, plan, atoi(t, r[2]))
		if err != nil {
			t.Fatal(err)
		}
		want := atoi(t, r[3])
		if d := int64(got) - want; d < -1 || d > 1 {
			t.Errorf("%s to %s mh: %d days, design says about %d", r[1], r[2], got, want)
		}
	}
	if _, err := DaysToReach(p, DailyPlan{}, 1000); err == nil {
		t.Error("zero daily hours should fail")
	}
}
