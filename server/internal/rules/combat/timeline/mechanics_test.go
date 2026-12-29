package timeline

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// jsonManual is one manual of testdata/formal_manuals.json, generated from
// data/config by gamedata/bind (TestFormalManualsGolden; the file must equal
// the formal binding, realm 金丹 per 04 §9.1). The harness fields after
// AssumeTarget are not in the file: they are the A14 dummy setup.
type jsonManual struct {
	Manual       build.ManualID
	Static       num.RatioFP // 04 §9.1 coefficient per second
	Basic        skill.Contract
	Bar          []skill.Contract
	Mechanics    Mechanics
	AssumeTarget []string

	Name            string // the manual ID
	KnownDeviation  string
	DummyIntervalMS int64
	DistanceMM      int64
}

type manualsFile struct {
	Statuses []combat.StatusDef
	Manuals  []jsonManual
}

// The A14 dummy harness (P0-A14 测试先行; DEC-2026-080, ISS-100).
const (
	manualAttack  = 10000
	manualHorizon = 3_600_000 // the no-gap run: 16–20 s cooldowns quantise a 60 s window
	// manualTolerance bounds the no-gap coefficient against static.
	manualTolerance num.BPS = 50
	// knownDeviationTolerance bounds 毒经 and 血煞 against static (DEC-2026-080).
	knownDeviationTolerance num.BPS = 400
	// jindanNodeTerms is the 毒经 金丹 node share of the 04 §9.1 static
	// value the kernel leaves out (DEC-2026-103): (1.6/10 + 0.25) × 0.125.
	jindanNodeTerms = 0.05125
	// dummySwing drives the take-hit mechanics (血煞反击): one hit a second.
	dummySwing = 1000
)

// knownDeviations are the static simplifications of 04 §9.1 the dynamic
// run departs from (DEC-2026-080, ISS-100).
var knownDeviations = map[build.ManualID]string{"bcd_du": "jindan_node", "zyw_xue": "counters"}

// formalStatuses returns the formal status rows of formal_manuals.json.
func formalStatuses(t testing.TB) []combat.StatusDef {
	t.Helper()
	return readManuals(t).Statuses
}

func readManuals(t testing.TB) manualsFile {
	t.Helper()
	b, err := os.ReadFile("testdata/formal_manuals.json")
	if err != nil {
		t.Fatal(err)
	}
	var f manualsFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// loadManuals returns the formal manuals with the A14 dummy setup: the
// distance at the start of the manual's band (04 §9.1 御风保持 5–8 米) and a
// swinging dummy for take-hit mechanics.
func loadManuals(t testing.TB) manualsFile {
	t.Helper()
	f := readManuals(t)
	for i, m := range f.Manuals {
		m.Name, m.KnownDeviation = string(m.Manual), knownDeviations[m.Manual]
		if len(m.Mechanics.Distance) > 0 {
			m.DistanceMM = int64(m.Mechanics.Distance[0].Min)
		}
		for _, r := range m.Mechanics.Resources {
			if slices.ContainsFunc(r.Gains, func(g GainRule) bool { return len(g.OnTakeHitAfter) > 0 }) {
				m.DummyIntervalMS = dummySwing
			}
		}
		f.Manuals[i] = m
	}
	if len(f.Manuals) != 8 {
		t.Fatalf("formal_manuals.json: %d manuals", len(f.Manuals))
	}
	return f
}

// striker is a combatant with attack fixed at a (no spread, no crit) so the
// damage on a zero-defense dummy is attack × coefficient.
func striker(f kernelFile, m jsonManual, a int64) Combatant {
	c := anchorFighter(f, "a", 0)
	c.Panel = panelOf(map[attr.StatID]int64{attr.StatAtkMin: a, attr.StatAtkMax: a, attr.StatHPMax: 1_000_000, attr.StatMPMax: 300, attr.StatMPRegen: 10000, attr.StatCritMult: 15000})
	c.BasicAttack = m.Basic
	c.SkillBar = slices.Clone(m.Bar)
	c.Policy = Policy{Kind: PolicyFullRhythm}
	c.Mechanics = cloneMech(m.Mechanics)
	return c
}

// cloneMech copies the slices tests append to.
func cloneMech(m Mechanics) Mechanics {
	m.Skills, m.Effects, m.ManaRefunds = slices.Clone(m.Skills), slices.Clone(m.Effects), slices.Clone(m.ManaRefunds)
	return m
}

func woodDummy(f kernelFile, m jsonManual) Combatant {
	d := anchorFighter(f, "z", 1)
	d.Panel = panelOf(map[attr.StatID]int64{attr.StatHPMax: 1 << 50, attr.StatAtkMin: 1, attr.StatAtkMax: 1})
	d.BasicAttack = skill.Contract{}
	if m.DummyIntervalMS > 0 {
		d.BasicAttack = skill.Contract{SkillID: "dummy-hit", Route: skill.RouteBasic, Cooldown: num.Millis(m.DummyIntervalMS), Coefficient: num.RatioOne, ChargeCount: 1}
	}
	return d
}

func manualScenario(m jsonManual, limit num.Millis) Scenario {
	return Scenario{Kind: "dummy", Scene: combat.ScenePVE, TimeLimit: limit, Seed: 1, TargetCount: 1,
		Distance: num.Millimetres(m.DistanceMM), AssumeTarget: m.AssumeTarget, RuleVersion: "r1", ConfigHash: "cfg"}
}

func coefPerSecond(r Result, id string, attack int64, limit num.Millis) float64 {
	return float64(breakdown(r, id).TotalDamage) / float64(attack) / (float64(limit) / num.MillisPerSecond)
}

// 02_requirements/04 §9.1 (P0-A14): every manual's standard bar on a single
// dummy, with the mechanics the formal configuration binds. In "no windup
// gap" mode the coefficient per second matches the static table within
// 0.5%; it is measured over a long horizon because a 60 s window quantises
// 16–20 s cooldowns (one cast is 1.7–2% of the total). Each bar also runs
// the 60 s dummy in normal mode; the gap to the static value is logged for
// the report. 毒经 and 血煞 carry known deviations of the static
// simplifications or kernel gaps (DEC-2026-080, ISS-100): 毒经's static
// 1.7077 (DEC-2026-103) counts its 金丹 node, which the kernel does not
// implement yet (P1-F), measured −3.0%; 血煞 +2.1% (against the
// DEC-2026-091 static 1.5190, counter phase). They are held to knownDeviationTolerance (4%)
// against the static value. This is only a "simulation is not broken" smoke
// check; balance is judged by gate P0-G05 against the 04 §9 target ranges
// using the simulated values.
func TestManualsAgainstStatic(t *testing.T) {
	p, f := loadKernel(t)
	mf := loadManuals(t)
	for _, m := range mf.Manuals {
		t.Run(m.Name, func(t *testing.T) {
			static := m.Static.Float64()
			c := striker(f, m, manualAttack)
			c.Policy.IgnoreWindupGaps = true
			limit := num.Millis(manualHorizon)
			r := run(t, p, manualScenario(m, limit), c, woodDummy(f, m))
			got := coefPerSecond(r, "a", manualAttack, limit)
			dev := got/static - 1
			switch m.KnownDeviation {
			case "":
				if math.Abs(dev) > manualTolerance.Float64() {
					t.Errorf("no-gap coefficient/s %.4f, static %.4f (%+.2f%%)", got, static, dev*100)
				}
			case "jindan_node":
				// §9.1 (DEC-2026-103) counts 毒蚀 at its dynamic average of 2.5
				// layers, which the kernel reproduces, and the 金丹 node
				// (每层毒蚀持续伤害+5%, ×1.125 at 2.5 layers) on 毒蚀 and 毒雾,
				// which the kernel does not implement (P1-F). Without the node
				// the run is static − (毒雾 1.6/10 + 毒蚀 0.25) × 0.125.
				if want := static - jindanNodeTerms; math.Abs(got/want-1) > manualTolerance.Float64() {
					t.Errorf("毒经 %.4f, want static − 金丹 node = %.4f", got, want)
				}
				if math.Abs(dev) > knownDeviationTolerance.Float64() {
					t.Errorf("毒经 %+.2f%% from static, over the known-deviation tolerance", dev*100)
				}
			case "counters":
				// §9.1 assumes a hit lands in 60% of 破阵冲's 0.6 s window; the
				// fixed-phase dummy decides this per run. Reported, not asserted.
				// The static value follows §9.1 as recomputed by DEC-2026-091
				// (震脉反击 on cooldown at 80% without a counter, §6.2; every
				// counter goes to a 270% 崩山拳). The test compares against the
				// design table and does not derive the baseline from the result.
				t.Logf("血煞 counters depend on the dummy's hit phase")
				if math.Abs(dev) > knownDeviationTolerance.Float64() {
					t.Errorf("血煞 %.4f, static %.4f (%+.2f%%), over the known-deviation tolerance", got, static, dev*100)
				}
			}
			t.Logf("%s: no-gap %.4f vs static %.4f (%+.2f%%)", m.Name, got, static, dev*100)

			n := striker(f, m, manualAttack)
			rn := run(t, p, manualScenario(m, 60_000), n, woodDummy(f, m))
			if len(rn.Events) == 0 {
				t.Fatal("60 s run produced no events")
			}
			gn := coefPerSecond(rn, "a", manualAttack, 60_000)
			t.Logf("%s: normal 60 s %.4f (%+.2f%% vs static)", m.Name, gn, (gn/static-1)*100)
		})
	}
}

func manual(t *testing.T, name string) jsonManual {
	t.Helper()
	for _, m := range loadManuals(t).Manuals {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no manual %s", name)
	return jsonManual{}
}

func resourceEvents(r Result, resource string) []Event {
	var out []Event
	for _, e := range r.Events {
		if e.Kind == EventResource && strings.HasPrefix(e.Note, resource+":") {
			out = append(out, e)
		}
	}
	return out
}

// 04 §5.3: three effective sword hits on the same target create 破绽; a
// consuming skill removes it.
func TestPoZhanCreatedAndConsumed(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "qmj_sha")
	m.AssumeTarget = nil
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[:1] // 破军斩 only
	r := run(t, p, manualScenario(m, 8000), c, woodDummy(f, m))
	evs := resourceEvents(r, "flaw")
	if len(evs) < 2 || evs[0].Note != "flaw:+1=1" {
		t.Fatalf("破绽 events %+v", evs)
	}
	gainedAt := evs[0].At
	hits := 0
	for _, e := range r.Events {
		if e.Kind == EventHit && e.Source == "a" && e.At <= gainedAt {
			hits++
		}
	}
	if hits != 3 {
		t.Fatalf("破绽 after %d hits, want 3", hits)
	}
	consumed := false
	for _, e := range evs {
		if e.Note == "flaw:-1=0" && e.Skill == "qmj_a1" {
			consumed = true
		}
	}
	if !consumed {
		t.Fatalf("破军斩 did not consume 破绽: %+v", evs)
	}
}

// 04 §5.3: 剑气 stacks at most three layers.
func TestJianQiMaxThree(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "qmj_qing")
	c := striker(f, m, 10000)
	c.SkillBar = nil
	r := run(t, p, manualScenario(m, 6000), c, woodDummy(f, m))
	for _, e := range resourceEvents(r, "sword_qi") {
		if strings.HasSuffix(e.Note, "=4") {
			t.Fatalf("剑气 above three layers: %+v", e)
		}
	}
	if n := len(resourceEvents(r, "sword_qi")); n == 0 {
		t.Fatal("no 剑气 gained")
	}
}

func firstHit(r Result, skillID build.SkillID) (Event, bool) {
	for _, e := range r.Events {
		if e.Kind == EventHit && e.Skill == skillID {
			return e, true
		}
	}
	return Event{}, false
}

// 04 §5.2: on a single target 万剑横扫 and 剑气回环 resolve at 70%.
func TestSingleTargetFactor(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "qmj_qing")
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[2:] // 剑气回环
	c.BasicAttack = skill.Contract{}
	single := run(t, p, manualScenario(m, 1000), c, woodDummy(f, m))
	sc := manualScenario(m, 1000)
	sc.TargetCount = 3
	d2, d3 := woodDummy(f, m), woodDummy(f, m)
	d2.ID, d3.ID = "z2", "z3"
	multi := run(t, p, sc, c, woodDummy(f, m), d2, d3) // three targets in the circle (DEC-2026-089)
	h1, _ := firstHit(single, "qmj_q1")
	h3, _ := firstHit(multi, "qmj_q1")
	// No 剑气 on the first cast: 80% either way; single target adds 70%.
	if h1.Damage.HPDamage != 7840 || h3.Damage.HPDamage != 11200 {
		t.Fatalf("剑气回环 single %d multi %d, want 7840 and 11200", h1.Damage.HPDamage, h3.Damage.HPDamage)
	}
}

// 04 §6.3: 血煞's counter forms on the first effective hit during active
// defence, does not stack and cannot form again within the same window.
func TestXueShaCounter(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "zyw_xue")
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[1:2] // 血战印 only
	c.BasicAttack = skill.Contract{}
	d := woodDummy(f, m)
	d.BasicAttack.Cooldown = 500
	r := run(t, p, manualScenario(m, 4000), c, d)
	gains := 0
	for _, e := range resourceEvents(r, "counter") {
		if strings.Contains(e.Note, ":+") {
			gains++
		}
	}
	if gains != 1 {
		t.Fatalf("counter formed %d times in one window", gains)
	}
}

// 04 §7.2, §7.3 (总指挥 2026-12-30: 无毒蚀不能使用, from one layer):
// 蚀骨引 is cast as soon as one 毒蚀 layer is on the target, settles 70%
// per layer consumed, and clears them.
func TestDuShiOneLayerBeforeShiGuYin(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "bcd_du")
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[2:] // 蚀骨引 only
	r := run(t, p, manualScenario(m, 6000), c, woodDummy(f, m))
	h, ok := firstHit(r, "bcd_d1")
	if !ok {
		t.Fatal("蚀骨引 never cast")
	}
	if h.At >= 2000 || h.Damage.HPDamage != 7000 {
		t.Fatalf("蚀骨引 at %d for %d, want at the first layer (< 2 s) and 1 × 70%%", h.At, h.Damage.HPDamage)
	}
	evs := resourceEvents(r, "poison_dot")
	cleared := false
	for _, e := range evs {
		if e.Skill == "bcd_d1" && strings.HasSuffix(e.Note, "=0") {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("毒蚀 not cleared by 蚀骨引: %+v", evs)
	}
}

// 04 §8.3: 御风's distance bonus applies only between 5 and 8 metres.
func TestDistanceBand(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "wly_feng")
	for d, want := range map[int64]int64{6000: 12000, 4000: 10000, 9000: 10000, 5000: 12000, 8000: 12000} {
		mm := m
		mm.DistanceMM = d
		c := striker(f, mm, 10000)
		c.SkillBar = nil
		r := run(t, p, manualScenario(mm, 500), c, woodDummy(f, mm))
		if h, _ := firstHit(r, "wly_a0"); h.Damage.HPDamage != want {
			t.Errorf("distance %d: %d, want %d", d, h.Damage.HPDamage, want)
		}
	}
}

func soulAbility(id string, coef int64, cd int64) skill.Contract {
	return skill.Contract{SkillID: build.SkillID(id), Route: skill.RouteSoul, Cooldown: num.Millis(cd), Windup: 300, CommitAt: 300,
		Coefficient: num.RatioFP(coef), Displacement: 4000, ChargeCount: 1}
}

// 08 §7: 穷奇裂魂's damage follows the grade coefficient; dash and cooldown
// do not change. Soul abilities cost no mana.
func TestQiongqiScaling(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "bcd_hui")
	low := striker(f, m, 10000)
	low.BasicAttack, low.SkillBar = skill.Contract{}, nil
	high := low
	low.SoulAbilities = []skill.Contract{soulAbility("qiongqi", 13000, 14000)}  // grade coefficient 1.00
	high.SoulAbilities = []skill.Contract{soulAbility("qiongqi", 14690, 14000)} // grade coefficient 1.13
	rl := run(t, p, manualScenario(m, 30_000), low, woodDummy(f, m))
	rh := run(t, p, manualScenario(m, 30_000), high, woodDummy(f, m))
	if len(casts(rl, "a")) != len(casts(rh, "a")) || len(casts(rl, "a")) != 3 {
		t.Fatalf("casts %d vs %d, want 3 each (14 s cooldown in 30 s)", len(casts(rl, "a")), len(casts(rh, "a")))
	}
	if dl, dh := breakdown(rl, "a").TotalDamage, breakdown(rh, "a").TotalDamage; float64(dh)/float64(dl) != 1.13 {
		t.Fatalf("damage ratio %v, want 1.13", float64(dh)/float64(dl))
	}
	if breakdown(rh, "a").ResourceSpent != 0 {
		t.Fatal("soul ability spent mana")
	}
}

func shieldEvents(r Result) []Event {
	var out []Event
	for _, e := range r.Events {
		if e.Kind == EventShield {
			out = append(out, e)
		}
	}
	return out
}

// 08 §7, 05 §6.5: 玄武镇守's 12% HP self shield is halved in field PVP.
func TestXuanwuShieldHalvedInPVP(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "bcd_hui")
	c := striker(f, m, 10000)
	c.BasicAttack, c.SkillBar = skill.Contract{}, nil
	c.SoulAbilities = []skill.Contract{{SkillID: "xuanwu", Route: skill.RouteSoul, Cooldown: 20000, Windup: 300, CommitAt: 300, SelfShield: 1200, ChargeCount: 1}}
	for scene, want := range map[combat.SceneType]int64{combat.ScenePVE: 120000, combat.ScenePVP: 60000} {
		sc := manualScenario(m, 1000)
		sc.Scene = scene
		evs := shieldEvents(run(t, p, sc, c, woodDummy(f, m)))
		if len(evs) != 1 || evs[0].Shield.Effective != want {
			t.Errorf("%s: shield %+v, want %d", scene, evs, want)
		}
	}
}

// 08 §7: 夔牛雷震 hitting a cast in its windup interrupts it.
func TestKuiniuInterrupts(t *testing.T) {
	p, f := loadKernel(t)
	a := anchorFighter(f, "a", 0)
	heavy := skill.Contract{SkillID: "heavy", Route: skill.RouteCore, Windup: 1500, CommitAt: 1500, Cooldown: 10000, Cost: 10, Coefficient: 30000, Interruptible: true, ChargeCount: 1}
	a.SkillBar, a.Policy = []skill.Contract{heavy}, Policy{Kind: PolicyFullRhythm}
	b := anchorFighter(f, "b", 1)
	b.SoulAbilities = []skill.Contract{{SkillID: "kuiniu", Route: skill.RouteSoul, Cooldown: 18000, Windup: 800, CommitAt: 800, Coefficient: 6000, ApplyEffectIDs: []string{"STUN"}, Duration: 700, ChargeCount: 1}}
	b.Policy = Policy{Kind: PolicyFullRhythm}
	r := run(t, p, pvp(2, 3000), a, b)
	for _, e := range r.Events {
		if e.Kind == EventInterrupt && e.Source == "a" && e.Skill == "heavy" && e.At == 800 {
			return
		}
	}
	t.Fatal("雷震 did not interrupt the windup")
}

// 04 §9.1, 07 §8: a set's skill bonus adds to the same output group as 破绽
// (1 + 20% + 10% = 1.30, not 1.2 × 1.1 = 1.32).
func TestSetBonusSameOutputGroup(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "qmj_sha")
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[:1]
	c.BasicAttack = skill.Contract{}
	c.Mechanics.Skills = append(c.Mechanics.Skills, SkillMod{Skill: "qmj_a1", Group: 1000})
	r := run(t, p, manualScenario(m, 500), c, woodDummy(f, m))
	if h, _ := firstHit(r, "qmj_a1"); h.Damage.HPDamage != 20800 { // 10000 × 1.6 × 1.30
		t.Fatalf("破军斩 with 破绽 and set: %d, want 20800", h.Damage.HPDamage)
	}
}

// 05 §8.1: a unique's trigger obeys its ICD and its derived hits trigger
// nothing further.
func TestUniqueTriggerLimits(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "qmj_sha")
	c := striker(f, m, 10000)
	c.SkillBar = nil
	c.Triggers = []combat.Trigger{{ID: "uni", Source: "UNI-RING-THUNDER", On: combat.TriggerOnHit, EffectID: "thunder", MinInterval: 2000, Emits: []string{combat.TriggerOnHit}}}
	c.Mechanics.Effects = []EffectDef{{ID: "thunder", Coefficient: 5000}}
	r := run(t, p, manualScenario(m, 10_000), c, woodDummy(f, m))
	derived := 0
	for _, e := range r.Events {
		if e.Kind == EventHit && e.Skill == "thunder" {
			derived++
		}
	}
	// Basic hits every 0.8 s for 10 s; a 2 s ICD allows at most 6 (t = 0, 2, …, 10).
	if derived == 0 || derived > 6 {
		t.Fatalf("derived hits %d, want 1–6", derived)
	}
}

// BenchmarkManuals60s: every manual's standard bar for 60 s on a dummy
// (sect resources, status stacking and DOT ticks through the kernel).
func BenchmarkManuals60s(b *testing.B) {
	p, f := loadKernel(b)
	mf := loadManuals(b)
	type job struct {
		sc Scenario
		cs []Combatant
	}
	var jobs []job
	for _, m := range mf.Manuals {
		jobs = append(jobs, job{manualScenario(m, 60_000), []Combatant{striker(f, m, manualAttack), woodDummy(f, m)}})
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, j := range jobs {
			if _, err := Run(p, j.sc, j.cs); err != nil {
				b.Fatal(err)
			}
		}
	}
}
