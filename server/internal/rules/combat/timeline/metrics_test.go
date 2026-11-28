package timeline

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

type scoringFile struct {
	MetricWindowMS   int64 `json:"metric_window_ms"`
	BurstWindowMS    int64 `json:"burst_window_ms"`
	RecoveryWindowMS int64 `json:"recovery_window_ms"`
	DisplayMinFP     int64 `json:"display_min_fp"`
	DisplayMaxFP     int64 `json:"display_max_fp"`
	ScoreScale       int64 `json:"score_scale"`
	UpgradeDropBPS   int64 `json:"upgrade_max_drop_bps"`
	Roles            []struct {
		Role     string `json:"role"`
		DPS      int64  `json:"dps"`
		EHP      int64  `json:"ehp"`
		Recovery int64  `json:"recovery"`
		Control  int64  `json:"control"`
		Mobility int64  `json:"mobility"`
	} `json:"roles"`
}

func loadScoring(t testing.TB) (MetricParams, ScoreParams) {
	t.Helper()
	b, err := os.ReadFile("testdata/scoring.json")
	if err != nil {
		t.Fatal(err)
	}
	var f scoringFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	mp := MetricParams{Window: num.Millis(f.MetricWindowMS), BurstWindow: num.Millis(f.BurstWindowMS), RecoveryWindow: num.Millis(f.RecoveryWindowMS)}
	sp := ScoreParams{DisplayMin: num.RatioFP(f.DisplayMinFP), DisplayMax: num.RatioFP(f.DisplayMaxFP), Scale: f.ScoreScale, UpgradeMaxDrop: num.BPS(f.UpgradeDropBPS)}
	for _, r := range f.Roles {
		sp.Roles = append(sp.Roles, RoleWeights{Role: r.Role, DPS: num.BPS(r.DPS), EHP: num.BPS(r.EHP), Recovery: num.BPS(r.Recovery), Control: num.BPS(r.Control), Mobility: num.BPS(r.Mobility)})
	}
	if err := sp.Validate(); err != nil {
		t.Fatalf("score params invalid: %v", err)
	}
	return mp, sp
}

func metricKernel(t testing.TB) Params {
	t.Helper()
	p, _ := loadKernel(t)
	p.Metrics, _ = loadScoring(t)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	return p
}

func plainStriker(f kernelFile) Combatant {
	c := striker(f, jsonManual{Basic: struct {
		ID         string `json:"id"`
		IntervalMS int64  `json:"interval_ms"`
		CoefFP     int64  `json:"coef_fp"`
	}{"basic", 800, 10000}}, 10000)
	c.Mechanics = Mechanics{}
	return c
}

func metricsOf(t *testing.T, r Result, id string) build.MetricSet {
	t.Helper()
	b := breakdown(r, id)
	if b.CombatantID == "" {
		t.Fatalf("no breakdown for %s", id)
	}
	return b.Metrics
}

func plainScenario(scene combat.SceneType) Scenario {
	return Scenario{Kind: "dummy", Scene: scene, TimeLimit: 60_000, Seed: 1, TargetCount: 1, RuleVersion: "r1", ConfigHash: "cfg"}
}

// 23 §4.1: DPS_60, Burst_3 and EHP on a crafted run.
func TestMetricDamageAndEHP(t *testing.T) {
	p := metricKernel(t)
	_, f := loadKernel(t)
	c := plainStriker(f)
	c.Panel.Stats[attr.StatHPMax] = attr.StatValue{Stat: attr.StatHPMax, Effective: 2000}
	c.Panel.Stats[attr.StatDef] = attr.StatValue{Stat: attr.StatDef, Effective: 60}
	c.Anchors.K = 100
	r := run(t, p, plainScenario(combat.ScenePVE), c, woodDummy(f, jsonManual{}))
	m := metricsOf(t, r, "a")
	// Basic hits of 10000 at 0, 0.8, …, 59.2 s and 60 s: 76 hits in [0, 60 s].
	if m.DPS60 != 760000.0/60 {
		t.Errorf("DPS_60 %v, want %v", m.DPS60, 760000.0/60)
	}
	if m.Burst3 != 40000 { // hits at 0, 0.8, 1.6, 2.4 s within any 3 s window
		t.Errorf("Burst_3 %d, want 40000", m.Burst3)
	}
	if m.EHP != 3200 { // 2000 × (100 + 60) / 100
		t.Errorf("EHP %d, want 3200", m.EHP)
	}
}

// 23 §4.1: Control_60 counts effective hard control only; immune applications
// (diminishing returns) count nothing.
func TestMetricControl(t *testing.T) {
	p := metricKernel(t)
	_, f := loadKernel(t)
	c := plainStriker(f)
	c.BasicAttack = skill.Contract{}
	c.SkillBar = []skill.Contract{{SkillID: "stun", Route: skill.RouteCore, Cooldown: 5000, Coefficient: 1000, ApplyEffectIDs: []string{"STUN"}, Duration: 1000, ChargeCount: 1}}
	r := run(t, p, plainScenario(combat.ScenePVE), c, woodDummy(f, jsonManual{}))
	if got := metricsOf(t, r, "a").Control60; got != 6250 { // casts at 0, 5, …, 60 s: (1000 + 500 + 250 + immune) × 3 + 1000
		t.Fatalf("Control_60 %d, want 6250", got)
	}
}

// 23 §4.1: Mobility_60 is skill displacement plus the move-speed gain over
// the window.
func TestMetricMobility(t *testing.T) {
	p := metricKernel(t)
	_, f := loadKernel(t)
	c := plainStriker(f)
	c.BasicAttack = skill.Contract{}
	c.Panel.Stats[attr.StatMoveSpeed] = attr.StatValue{Stat: attr.StatMoveSpeed, Effective: 4500}
	c.Panel.Stats[attr.StatMoveSpeedBonus] = attr.StatValue{Stat: attr.StatMoveSpeedBonus, Effective: 1000}
	c.SkillBar = []skill.Contract{{SkillID: "dash", Route: skill.RouteCore, Cooldown: 14000, Coefficient: 7000, Displacement: 6000, ChargeCount: 1}}
	r := run(t, p, plainScenario(combat.ScenePVE), c, woodDummy(f, jsonManual{}))
	if got := metricsOf(t, r, "a").Mobility60; got != 57000 { // 5 dashes × 6 m + 4.5 m/s × 10% × 60 s
		t.Fatalf("Mobility_60 %d, want 57000", got)
	}
}

// 23 §4.1, BG-06: Recovery_5 counts effective heal, lifesteal and new
// shields; overheal and a weaker repeat of the same shield count nothing.
func TestMetricRecoveryBG06(t *testing.T) {
	p := metricKernel(t)
	_, f := loadKernel(t)
	c := plainStriker(f)
	c.BasicAttack = skill.Contract{}
	c.SkillBar = []skill.Contract{{SkillID: "heal", Route: skill.RouteCore, Cooldown: 1000, ChargeCount: 1}}
	c.Mechanics.Skills = []SkillMod{{Skill: "heal", HealMaxHP: 1000}}
	full := run(t, p, plainScenario(combat.ScenePVE), c, woodDummy(f, jsonManual{}))
	if got := metricsOf(t, full, "a").Recovery5; got != 0 {
		t.Fatalf("overheal counted: Recovery_5 %d", got)
	}
	s := plainStriker(f)
	s.BasicAttack = skill.Contract{}
	s.SkillBar = []skill.Contract{{SkillID: "shield", Route: skill.RouteCore, Cooldown: 1000, SelfShield: 1000, Duration: 30_000, ChargeCount: 1}}
	sh := run(t, p, plainScenario(combat.ScenePVE), s, woodDummy(f, jsonManual{}))
	if got := metricsOf(t, sh, "a").Recovery5; got != 100_000 { // 10% of 1,000,000 once; recasts add nothing
		t.Fatalf("repeated shield counted: Recovery_5 %d, want 100000", got)
	}
	// Damage taken then healed: the effective heal counts, up to the missing HP.
	h := plainStriker(f)
	h.BasicAttack = skill.Contract{}
	h.SkillBar = c.SkillBar
	h.Mechanics = c.Mechanics
	d := woodDummy(f, jsonManual{DummyIntervalMS: 1000})
	d.Panel.Stats[attr.StatAtkMin] = attr.StatValue{Stat: attr.StatAtkMin, Effective: 5000}
	d.Panel.Stats[attr.StatAtkMax] = attr.StatValue{Stat: attr.StatAtkMax, Effective: 5000}
	hr := run(t, p, plainScenario(combat.ScenePVE), h, d)
	if got := metricsOf(t, hr, "a").Recovery5; got <= 0 || got > 5*5000 {
		t.Fatalf("Recovery_5 %d, want within the damage taken in 5 s", got)
	}
}

// BG-05: a PVE-only damage affix adds nothing to PVP DPS.
func TestPVEAffixZeroInPVPBG05(t *testing.T) {
	p := metricKernel(t)
	p.Attr = attr.Params{FormulaVersion: "attr-test", CapVersion: "caps-test"}
	_, f := loadKernel(t)
	src := []attr.Source{
		{ID: "atk.min", Stat: attr.StatAtkMin, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 10000},
		{ID: "atk.max", Stat: attr.StatAtkMax, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 10000},
		{ID: "hp", Stat: attr.StatHPMax, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 1_000_000},
		{ID: "pve.affix", Group: "pve", Stat: attr.StatDamageBonus, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Conditions: []attr.ConditionTag{"SCENE_PVE"}, Raw: 2000},
	}
	agg, err := attr.Aggregate(p.Attr, attr.LayerCombat, src, attr.Context{PanelVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	with := plainStriker(f)
	with.Panel, with.Snapshot = agg.Panel, &agg.Snapshot
	without := plainStriker(f)
	pve := plainScenario(combat.ScenePVE)
	pve.Conditions = []attr.ConditionTag{"SCENE_PVE"}
	pvp := plainScenario(combat.ScenePVP)
	mPVE := metricsOf(t, run(t, p, pve, with, woodDummy(f, jsonManual{})), "a")
	mPVP := metricsOf(t, run(t, p, pvp, with, woodDummy(f, jsonManual{})), "a")
	base := metricsOf(t, run(t, p, pvp, without, woodDummy(f, jsonManual{})), "a")
	if mPVP.DPS60 != base.DPS60 {
		t.Fatalf("PVE affix changed PVP DPS: %v vs %v", mPVP.DPS60, base.DPS60)
	}
	if mPVE.DPS60 <= mPVP.DPS60 {
		t.Fatalf("PVE affix not applied in PVE: %v", mPVE.DPS60)
	}
}

// Metrics composes the PVE and PVP runs of one combatant.
func TestMetricsVector(t *testing.T) {
	p := metricKernel(t)
	_, f := loadKernel(t)
	pve := run(t, p, plainScenario(combat.ScenePVE), plainStriker(f), woodDummy(f, jsonManual{}))
	pvp := run(t, p, plainScenario(combat.ScenePVP), plainStriker(f), woodDummy(f, jsonManual{}))
	v, err := Metrics(p, pve, pvp, "a")
	if err != nil {
		t.Fatal(err)
	}
	if v.PVE != metricsOf(t, pve, "a") || v.PVP != metricsOf(t, pvp, "a") || v.PVP.DPS60 >= v.PVE.DPS60 {
		t.Fatalf("vector %+v", v)
	}
	if _, err := Metrics(p, pve, pvp, "nobody"); err == nil {
		t.Fatal("unknown combatant accepted")
	}
}

func set(d, burst, ehp, rec, ctl, mob int64) build.MetricSet {
	return build.MetricSet{DPS60: float64(d), Burst3: burst, EHP: ehp, Recovery5: rec, Control60: num.Millis(ctl), Mobility60: num.Millimetres(mob)}
}

// 23 §4.2: the four roles' weights each total 100%; single items display
// within 0.50–1.80 while the raw ratio is kept.
func TestScoreWeightsAndClamp(t *testing.T) {
	_, sp := loadScoring(t)
	bad := sp
	bad.Roles = append([]RoleWeights(nil), sp.Roles...)
	bad.Roles[0].DPS++
	if bad.Validate() == nil {
		t.Fatal("weights not totalling 100% accepted")
	}
	baseline := set(100, 0, 1000, 100, 1000, 1000)
	s, err := DisplayScore(sp, set(300, 0, 1000, 100, 1000, 1000), baseline, "DPS")
	if err != nil {
		t.Fatal(err)
	}
	if s.Raw.DPS != 3 || s.Display.DPS != 1.8 {
		t.Fatalf("raw %v display %v, want 3 and 1.8", s.Raw.DPS, s.Display.DPS)
	}
	low, _ := DisplayScore(sp, set(10, 0, 1000, 100, 1000, 1000), baseline, "DPS")
	if low.Display.DPS != 0.5 || low.Raw.DPS != 0.1 {
		t.Fatalf("low clamp %+v", low)
	}
	// 1000 × (0.45×1.8 + 0.20 + 0.10 + 0.10 + 0.15) = 1360
	if s.Score != 1360 {
		t.Fatalf("score %d, want 1360", s.Score)
	}
}

// BG-12: switching role reweights the score; the metrics are untouched.
func TestRoleSwitchBG12(t *testing.T) {
	_, sp := loadScoring(t)
	m := set(150, 0, 900, 120, 800, 1100)
	keep := m
	baseline := set(100, 0, 1000, 100, 1000, 1000)
	dps, _ := DisplayScore(sp, m, baseline, "DPS")
	tank, _ := DisplayScore(sp, m, baseline, "TANK")
	if dps.Score == tank.Score || !reflect.DeepEqual(m, keep) || dps.Raw != tank.Raw {
		t.Fatalf("role switch: %d vs %d", dps.Score, tank.Score)
	}
	if _, err := DisplayScore(sp, m, baseline, "BARD"); err == nil {
		t.Fatal("unknown role accepted")
	}
	if math.Abs(dps.Raw.DPS-1.5) > 1e-12 {
		t.Fatalf("raw DPS ratio %v", dps.Raw.DPS)
	}
}

// 23 §4.3: the comparator gives clear upgrade, situational upgrade or cannot
// decide; equal metrics (whatever the grade) are never a clear upgrade.
func TestCompare(t *testing.T) {
	_, sp := loadScoring(t)
	base := build.MetricVector{PVE: set(100, 300, 1000, 100, 1000, 1000), PVP: set(90, 270, 1000, 100, 1000, 1000)}
	up := build.MetricVector{PVE: set(110, 330, 990, 100, 1000, 1000), PVP: set(99, 297, 990, 100, 1000, 1000)} // EHP −1%
	if v := Compare(sp, base, up, CompareFlags{}); v.Verdict != VerdictClear {
		t.Errorf("clear upgrade: %+v", v)
	}
	drop := up
	drop.PVE.EHP, drop.PVP.EHP = 970, 970 // −3%
	if v := Compare(sp, base, drop, CompareFlags{}); v.Verdict == VerdictClear {
		t.Errorf("3%% EHP drop judged clear: %+v", v)
	}
	split := build.MetricVector{PVE: set(120, 360, 1000, 100, 1000, 1000), PVP: set(80, 240, 1000, 100, 1000, 1000)}
	if v := Compare(sp, base, split, CompareFlags{}); v.Verdict != VerdictSituational {
		t.Errorf("PVE up, PVP down: %+v", v)
	}
	if v := Compare(sp, base, up, CompareFlags{NewSetThreshold: true}); v.Verdict != VerdictUndecidable {
		t.Errorf("set threshold change: %+v", v)
	}
	if v := Compare(sp, base, base, CompareFlags{}); v.Verdict == VerdictClear {
		t.Errorf("equal metrics judged a clear upgrade: %+v", v)
	}
}
