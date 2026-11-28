package timeline

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

type jsonGain struct {
	Skills        []string `json:"skills"`
	HitsPerStack  int      `json:"hits_per_stack"`
	Stacks        int      `json:"stacks"`
	RequireTarget string   `json:"require_target"`
	AfterSkills   []string `json:"on_take_hit_after"`
	WindowMS      int64    `json:"window_ms"`
	WhileBuff     string   `json:"while_buff"`
	MinDamageBPS  int64    `json:"min_damage_bps"`
}

type jsonConsume struct {
	Skill          string `json:"skill"`
	Mode           string `json:"mode"`
	MinStacks      int    `json:"min_stacks"`
	GroupBPS       int64  `json:"group_bps"`
	GroupPerStack  int64  `json:"group_per_stack_bps"`
	CoefPerStackFP int64  `json:"coef_per_stack_fp"`
	CoefOverFP     int64  `json:"coef_override_fp"`
	WithoutFP      int64  `json:"without_fp"`
	Require        bool   `json:"require"`
}

type jsonMechanics struct {
	Resources []struct {
		Status     string        `json:"status"`
		OnTarget   bool          `json:"on_target"`
		DurationMS int64         `json:"duration_ms"`
		TickMS     int64         `json:"tick_interval_ms"`
		TickCoefFP int64         `json:"tick_coef_fp"`
		Gains      []jsonGain    `json:"gains"`
		Consumes   []jsonConsume `json:"consumes"`
	} `json:"resources"`
	Cooldowns []struct {
		OnHit         string `json:"on_hit"`
		RequireTarget string `json:"require_target"`
		Reduce        string `json:"reduce"`
		AmountMS      int64  `json:"amount_ms"`
		ICDMS         int64  `json:"icd_ms"`
	} `json:"cooldowns"`
	Skills []struct {
		Skill    string `json:"skill"`
		SingleFP int64  `json:"single_target_fp"`
	} `json:"skills"`
	Distance []struct {
		MinMM    int64 `json:"min_mm"`
		MaxMM    int64 `json:"max_mm"`
		FactorFP int64 `json:"factor_fp"`
	} `json:"distance"`
	Buffs []struct {
		ID            string `json:"id"`
		Skill         string `json:"skill"`
		Status        string `json:"status"`
		OnTarget      bool   `json:"on_target"`
		OnHit         bool   `json:"on_hit"`
		Stat          string `json:"stat"`
		Kind          string `json:"kind"`
		Value         int64  `json:"value"`
		DurationMS    int64  `json:"duration_ms"`
		PVPSelfScale  bool   `json:"pvp_self_scale"`
		RequireTarget string `json:"require_target"`
	} `json:"buffs"`
	ManaRefunds []struct {
		Status    string `json:"status"`
		MinStacks int    `json:"min_stacks"`
		MaxMPBPS  int64  `json:"max_mp_bps"`
		ICDMS     int64  `json:"icd_ms"`
	} `json:"mana_refunds"`
	Shields []struct {
		Skill      string `json:"skill"`
		MinTargets int    `json:"min_targets"`
		AfterBuff  string `json:"after_buff"`
		Consume    string `json:"consume"`
		MaxHPBPS   int64  `json:"max_hp_bps"`
		DurationMS int64  `json:"duration_ms"`
		ICDMS      int64  `json:"icd_ms"`
	} `json:"shields"`
	Interrupts []struct {
		Skill       string `json:"skill"`
		MPCostBPS   int64  `json:"mp_cost_bps"`
		CooldownBPS int64  `json:"cooldown_bps"`
	} `json:"interrupts"`
}

type jsonManual struct {
	Name           string  `json:"name"`
	Static         float64 `json:"static"`
	KnownDeviation string  `json:"known_deviation"`
	Basic          struct {
		ID         string `json:"id"`
		IntervalMS int64  `json:"interval_ms"`
		CoefFP     int64  `json:"coef_fp"`
	} `json:"basic"`
	Bar []struct {
		ID            string `json:"id"`
		CooldownMS    int64  `json:"cd_ms"`
		WindupMS      int64  `json:"windup_ms"`
		CoefFP        int64  `json:"coef_fp"`
		Cost          int64  `json:"cost"`
		Hits          int    `json:"hits"`
		Interruptible bool   `json:"interruptible"`
		MaxTargets    int    `json:"max_targets"`
		Shape         string `json:"shape"`
	} `json:"bar"`
	AssumeTarget    []string      `json:"assume_target"`
	DummyIntervalMS int64         `json:"dummy_interval_ms"`
	DistanceMM      int64         `json:"distance_mm"`
	Mechanics       jsonMechanics `json:"mechanics"`
}

type manualsFile struct {
	Attack       int64 `json:"attack"`
	HorizonMS    int64 `json:"horizon_ms"`
	ToleranceBPS int64 `json:"tolerance_bps"`
	// KnownDeviationToleranceBPS bounds 毒经 and 血煞 against static (DEC-2026-080).
	KnownDeviationToleranceBPS int64        `json:"known_deviation_tolerance_bps"`
	Manuals                    []jsonManual `json:"manuals"`
}

func skillIDs(ss []string) []build.SkillID {
	var out []build.SkillID
	for _, s := range ss {
		out = append(out, build.SkillID(s))
	}
	return out
}

func (j jsonMechanics) mechanics(m jsonManual) Mechanics {
	var out Mechanics
	for _, r := range j.Resources {
		d := ResourceDef{Status: r.Status, OnTarget: r.OnTarget, Duration: num.Millis(r.DurationMS),
			TickInterval: num.Millis(r.TickMS), TickCoef: num.RatioFP(r.TickCoefFP)}
		for _, g := range r.Gains {
			d.Gains = append(d.Gains, GainRule{Skills: skillIDs(g.Skills), HitsPerStack: g.HitsPerStack, Stacks: g.Stacks,
				RequireTarget: g.RequireTarget, OnTakeHitAfter: skillIDs(g.AfterSkills), Window: num.Millis(g.WindowMS),
				WhileBuff: g.WhileBuff, MinDamage: num.BPS(g.MinDamageBPS)})
		}
		for _, c := range r.Consumes {
			d.Consumes = append(d.Consumes, ConsumeRule{Skill: build.SkillID(c.Skill), Mode: c.Mode, MinStacks: c.MinStacks,
				Group: num.BPS(c.GroupBPS), GroupPerStack: num.BPS(c.GroupPerStack), CoefPerStack: num.RatioFP(c.CoefPerStackFP),
				CoefOverride: num.RatioFP(c.CoefOverFP), Without: num.RatioFP(c.WithoutFP), Require: c.Require})
		}
		out.Resources = append(out.Resources, d)
	}
	for _, c := range j.Cooldowns {
		out.Cooldowns = append(out.Cooldowns, CooldownRule{OnHit: build.SkillID(c.OnHit), RequireTarget: c.RequireTarget,
			Reduce: build.SkillID(c.Reduce), Amount: num.Millis(c.AmountMS), ICD: num.Millis(c.ICDMS)})
	}
	for _, s := range j.Skills {
		out.Skills = append(out.Skills, SkillMod{Skill: build.SkillID(s.Skill), SingleTarget: num.RatioFP(s.SingleFP)})
	}
	for _, b := range m.Bar {
		if b.Hits > 1 {
			out.Skills = append(out.Skills, SkillMod{Skill: build.SkillID(b.ID), Hits: b.Hits})
		}
	}
	for _, d := range j.Distance {
		out.Distance = append(out.Distance, DistanceBand{Min: num.Millimetres(d.MinMM), Max: num.Millimetres(d.MaxMM), Factor: num.RatioFP(d.FactorFP)})
	}
	j.nodes(&out)
	return out
}

// nodes adds the buffs and the node mana refunds, shields and interrupt
// rules (DEC-2026-089).
func (j jsonMechanics) nodes(out *Mechanics) {
	kinds := map[string]attr.ValueKind{"fixed": attr.KindFixed, "ratio": attr.KindRatio} // unset: the kernel default (fixed)
	for _, b := range j.Buffs {
		out.Buffs = append(out.Buffs, BuffDef{ID: b.ID, Skill: build.SkillID(b.Skill), Status: b.Status, OnTarget: b.OnTarget, OnHit: b.OnHit,
			Stat: attr.StatID(b.Stat), Kind: kinds[b.Kind], Value: b.Value, Duration: num.Millis(b.DurationMS), PVPSelfScale: b.PVPSelfScale,
			RequireTarget: b.RequireTarget})
	}
	for _, r := range j.ManaRefunds {
		out.ManaRefunds = append(out.ManaRefunds, ManaRefundRule{Status: r.Status, MinStacks: r.MinStacks, MaxMP: num.BPS(r.MaxMPBPS), ICD: num.Millis(r.ICDMS)})
	}
	for _, r := range j.Shields {
		out.Shields = append(out.Shields, ShieldRule{Skill: build.SkillID(r.Skill), MinTargets: r.MinTargets, AfterBuff: r.AfterBuff, Consume: r.Consume,
			MaxHP: num.BPS(r.MaxHPBPS), Duration: num.Millis(r.DurationMS), ICD: num.Millis(r.ICDMS)})
	}
	for _, r := range j.Interrupts {
		out.Interrupts = append(out.Interrupts, InterruptRule{Skill: build.SkillID(r.Skill), MPCost: num.BPS(r.MPCostBPS), Cooldown: num.BPS(r.CooldownBPS)})
	}
}

func loadManuals(t testing.TB) manualsFile {
	t.Helper()
	b, err := os.ReadFile("testdata/manuals.json")
	if err != nil {
		t.Fatal(err)
	}
	var f manualsFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// striker is a combatant with attack fixed at a (no spread, no crit) so the
// damage on a zero-defense dummy is attack × coefficient.
func striker(f kernelFile, m jsonManual, a int64) Combatant {
	c := anchorFighter(f, "a", 0)
	c.Panel = panelOf(map[attr.StatID]int64{attr.StatAtkMin: a, attr.StatAtkMax: a, attr.StatHPMax: 1_000_000, attr.StatMPMax: 300, attr.StatMPRegen: 10000, attr.StatCritMult: 15000})
	c.BasicAttack = skill.Contract{SkillID: build.SkillID(m.Basic.ID), Route: skill.RouteBasic, Cooldown: num.Millis(m.Basic.IntervalMS), Coefficient: num.RatioFP(m.Basic.CoefFP), ChargeCount: 1}
	for _, b := range m.Bar {
		c.SkillBar = append(c.SkillBar, skill.Contract{SkillID: build.SkillID(b.ID), Route: skill.RouteCore, Cooldown: num.Millis(b.CooldownMS),
			Windup: num.Millis(b.WindupMS), CommitAt: num.Millis(b.WindupMS), Coefficient: num.RatioFP(b.CoefFP), Cost: b.Cost,
			Interruptible: b.Interruptible, MaxTargets: b.MaxTargets, Shape: b.Shape, ChargeCount: 1})
	}
	c.Policy = Policy{Kind: PolicyFullRhythm}
	c.Mechanics = m.Mechanics.mechanics(m)
	return c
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
// dummy. In "no windup gap" mode the coefficient per second matches the
// static table within 0.5%; it is measured over a long horizon because a
// 60 s window quantises 16–20 s cooldowns (one cast is 1.7–2% of the total).
// Each bar also runs the 60 s dummy in normal mode; the gap to the static
// value is logged for the report. 毒经 and 血煞 carry known deviations of the
// static simplifications (DEC-2026-080, ISS-100): measured +3.2% (毒经, 毒蚀
// averages 2.5 layers) and +2.2% (血煞, counter phase), so they are held to
// known_deviation_tolerance_bps (4%) against the static value. This is only a
// "simulation is not broken" smoke check; balance is judged by gate P0-G05
// against the 04 §9 target ranges using the simulated values.
func TestManualsAgainstStatic(t *testing.T) {
	p, f := loadKernel(t)
	mf := loadManuals(t)
	for _, m := range mf.Manuals {
		t.Run(m.Name, func(t *testing.T) {
			c := striker(f, m, mf.Attack)
			c.Policy.IgnoreWindupGaps = true
			limit := num.Millis(mf.HorizonMS)
			r := run(t, p, manualScenario(m, limit), c, woodDummy(f, m))
			got := coefPerSecond(r, "a", mf.Attack, limit)
			dev := got/m.Static - 1
			switch m.KnownDeviation {
			case "":
				if math.Abs(dev) > num.BPS(mf.ToleranceBPS).Float64() {
					t.Errorf("no-gap coefficient/s %.4f, static %.4f (%+.2f%%)", got, m.Static, dev*100)
				}
			case "dot_layers":
				// §9.1 counts 毒蚀 at an average of 2 layers; dynamically the
				// layers rebuild to 3 within 3 s of each 蚀骨引 and average
				// (0+1+2+3×9)/12 = 2.5, i.e. +0.05 coefficient/s.
				if want := m.Static + 0.05; math.Abs(got/want-1) > num.BPS(mf.ToleranceBPS).Float64() {
					t.Errorf("毒经 %.4f, want static + 0.05 = %.4f", got, want)
				}
				if math.Abs(dev) > num.BPS(mf.KnownDeviationToleranceBPS).Float64() {
					t.Errorf("毒经 %+.2f%% from static, over the known-deviation tolerance", dev*100)
				}
			case "counters":
				// §9.1 assumes a hit lands in 60% of 破阵冲's 0.6 s window; the
				// fixed-phase dummy decides this per run. Reported, not asserted.
				// §9.1 also lets 震脉反击 consume a counter every 18 s at 160%;
				// 04 §6.2 lets it cast without one at 80% (DEC-2026-089 fixed
				// the test data, which had forbidden that), so the full-rhythm
				// policy casts it on cooldown and the counter it would have
				// taken goes to a 270% 崩山拳 instead: + 1.6 × 0.8 / 18 =
				// +0.0711/s over static (1.6 lost, 1.6 regained by the basic).
				// The known-deviation tolerance is held against static + 0.0711.
				t.Logf("血煞 counters depend on the dummy's hit phase")
				if want := m.Static + 1.6*0.8/18; math.Abs(got/want-1) > num.BPS(mf.KnownDeviationToleranceBPS).Float64() {
					t.Errorf("血煞 %.4f, want static + 0.0711 = %.4f within the known-deviation tolerance", got, want)
				}
			}
			t.Logf("%s: no-gap %.4f vs static %.4f (%+.2f%%)", m.Name, got, m.Static, dev*100)

			n := striker(f, m, mf.Attack)
			rn := run(t, p, manualScenario(m, 60_000), n, woodDummy(f, m))
			if len(rn.Events) == 0 {
				t.Fatal("60 s run produced no events")
			}
			gn := coefPerSecond(rn, "a", mf.Attack, 60_000)
			t.Logf("%s: normal 60 s %.4f (%+.2f%% vs static)", m.Name, gn, (gn/m.Static-1)*100)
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
	m := manual(t, "青冥·杀伐")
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
		if e.Note == "flaw:-1=0" && e.Skill == "QMJ-A1" {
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
	m := manual(t, "青冥·青元")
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
	m := manual(t, "青冥·青元")
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[2:] // 剑气回环
	c.BasicAttack = skill.Contract{}
	single := run(t, p, manualScenario(m, 1000), c, woodDummy(f, m))
	sc := manualScenario(m, 1000)
	sc.TargetCount = 3
	d2, d3 := woodDummy(f, m), woodDummy(f, m)
	d2.ID, d3.ID = "z2", "z3"
	multi := run(t, p, sc, c, woodDummy(f, m), d2, d3) // three targets in the circle (DEC-2026-089)
	h1, _ := firstHit(single, "QMJ-Q1")
	h3, _ := firstHit(multi, "QMJ-Q1")
	// No 剑气 on the first cast: 80% either way; single target adds 70%.
	if h1.Damage.HPDamage != 7840 || h3.Damage.HPDamage != 11200 {
		t.Fatalf("剑气回环 single %d multi %d, want 7840 and 11200", h1.Damage.HPDamage, h3.Damage.HPDamage)
	}
}

// 04 §6.3: 血煞's counter forms on the first effective hit during active
// defence, does not stack and cannot form again within the same window.
func TestXueShaCounter(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "镇岳·血煞")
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

// 04 §7.3, §4.3: 蚀骨引 needs three full 毒蚀 layers and clears them.
func TestDuShiFullBeforeShiGuYin(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "百草·毒经")
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[2:] // 蚀骨引 only
	r := run(t, p, manualScenario(m, 6000), c, woodDummy(f, m))
	h, ok := firstHit(r, "BCD-D1")
	if !ok {
		t.Fatal("蚀骨引 never cast")
	}
	if h.At < 2000 || h.Damage.HPDamage != 21000 {
		t.Fatalf("蚀骨引 at %d for %d, want after 3 layers (≥ 2 s) and 3 × 70%%", h.At, h.Damage.HPDamage)
	}
	evs := resourceEvents(r, "poison_dot")
	cleared := false
	for _, e := range evs {
		if e.Skill == "BCD-D1" && strings.HasSuffix(e.Note, "=0") {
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
	m := manual(t, "万灵·御风")
	for d, want := range map[int64]int64{6000: 12000, 4000: 10000, 9000: 10000, 5000: 12000, 8000: 12000} {
		mm := m
		mm.DistanceMM = d
		c := striker(f, mm, 10000)
		c.SkillBar = nil
		r := run(t, p, manualScenario(mm, 500), c, woodDummy(f, mm))
		if h, _ := firstHit(r, "WLY-A0"); h.Damage.HPDamage != want {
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
	m := manual(t, "百草·回春")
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
	m := manual(t, "百草·回春")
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
	m := manual(t, "青冥·杀伐")
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[:1]
	c.BasicAttack = skill.Contract{}
	c.Mechanics.Skills = append(c.Mechanics.Skills, SkillMod{Skill: "QMJ-A1", Group: 1000})
	r := run(t, p, manualScenario(m, 500), c, woodDummy(f, m))
	if h, _ := firstHit(r, "QMJ-A1"); h.Damage.HPDamage != 20800 { // 10000 × 1.6 × 1.30
		t.Fatalf("破军斩 with 破绽 and set: %d, want 20800", h.Damage.HPDamage)
	}
}

// 05 §8.1: a unique's trigger obeys its ICD and its derived hits trigger
// nothing further.
func TestUniqueTriggerLimits(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "青冥·杀伐")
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
		jobs = append(jobs, job{manualScenario(m, 60_000), []Combatant{striker(f, m, mf.Attack), woodDummy(f, m)}})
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
