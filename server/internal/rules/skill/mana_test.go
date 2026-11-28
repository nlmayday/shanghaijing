package skill

import (
	"errors"
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type catalogSkill struct {
	ID            string `json:"id"`
	Owner         string `json:"owner"`
	Route         string `json:"route"`
	Finisher      bool   `json:"finisher"`
	CooldownMS    int64  `json:"cd_ms"`
	WindupMS      int64  `json:"windup_ms"`
	CoefFP        int64  `json:"coef_fp"`
	WithoutFP     int64  `json:"without_state_fp"`
	BudgetFP      int64  `json:"budget_fp"`
	Mana          int64  `json:"mana"`
	Class         string `json:"class"`
	HPBPS         int64  `json:"hp_bps"`
	SelfShieldBPS int64  `json:"self_shield_bps"`
	ControlMS     int64  `json:"control_ms"`
	DispMM        int64  `json:"disp_mm"`
	MaxTargets    int    `json:"max_targets"`
}

func (c catalogSkill) contract() Contract {
	return Contract{
		SkillID: build.SkillID(c.ID), Owner: c.Owner, Route: c.Route, IsFinisher: c.Finisher, UnlockNode: 1,
		Windup: num.Millis(c.WindupMS), CommitAt: num.Millis(c.WindupMS), Cooldown: num.Millis(c.CooldownMS),
		Coefficient: num.RatioFP(c.CoefFP), WithoutStateFactor: num.RatioFP(c.WithoutFP), BudgetCoefficient: num.RatioFP(c.BudgetFP), Cost: c.Mana,
		BudgetClass: c.Class, MaxHPRatio: num.BPS(c.HPBPS), SelfShield: num.BPS(c.SelfShieldBPS),
		ControlDuration: num.Millis(c.ControlMS), Displacement: num.Millimetres(c.DispMM),
		LongDisplacement: c.Finisher && c.DispMM > 6000, MaxTargets: c.MaxTargets, ChargeCount: 1, ResourceID: "MP",
	}
}

type catalogFile struct {
	Mana struct {
		BaseFP          int64 `json:"base_fp"`
		PerBudgetFP     int64 `json:"per_budget_fp"`
		PerCooldownSFP  int64 `json:"per_cooldown_second_fp"`
		HPRatioWeight   int64 `json:"hp_ratio_weight"`
		HardControlFP   int64 `json:"hard_control_per_second_fp"`
		DisplacementFP  int64 `json:"displacement_per_metre_fp"`
		LightFunctionFP int64 `json:"light_function_fp"`
		HeavyFunctionFP int64 `json:"heavy_function_fp"`
		BaseRegenBPS    int64 `json:"base_regen_bps"`
		PeakWindowMS    int64 `json:"peak_window_ms"`
	} `json:"mana_params"`
	Ranges []struct {
		Class        string `json:"class"`
		CoefMinFP    int64  `json:"coef_min_fp"`
		CoefMaxFP    int64  `json:"coef_max_fp"`
		CDMinMS      int64  `json:"cd_min_ms"`
		CDMaxMS      int64  `json:"cd_max_ms"`
		HPMinBPS     int64  `json:"hp_min_bps"`
		HPMaxBPS     int64  `json:"hp_max_bps"`
		ControlMinMS int64  `json:"control_min_ms"`
		ControlMaxMS int64  `json:"control_max_ms"`
	} `json:"budget_ranges"`
	Limits struct {
		DispMinMM     int64 `json:"displacement_min_mm"`
		DispMaxMM     int64 `json:"displacement_max_mm"`
		SelfShieldBPS int64 `json:"self_shield_max_bps"`
	} `json:"function_limits"`
	Exceptions []struct {
		Skill  string `json:"skill"`
		Reason string `json:"reason"`
	} `json:"exceptions"`
	Skills []catalogSkill `json:"skills"`
}

// catalogParams is testParams with the 32-skill catalog as the skill table.
func catalogParams(t testing.TB) (Params, catalogFile) {
	t.Helper()
	p := testParams(t)
	var f catalogFile
	loadJSON(t, "testdata/catalog.json", &f)
	p.Skills = nil
	for _, s := range f.Skills {
		p.Skills = append(p.Skills, s.contract())
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("catalog params invalid: %v", err)
	}
	return p, f
}

func exceptions(f catalogFile) []BudgetException {
	var out []BudgetException
	for _, e := range f.Exceptions {
		out = append(out, BudgetException{SkillID: build.SkillID(e.Skill), Reason: e.Reason})
	}
	return out
}

// §9.2: the 32 active skills' mana cost from the unified formula matches the
// table one by one (破军斩 6, 不动壁 16); the four basic attacks cost 0.
func TestManaCostTable(t *testing.T) {
	p, f := catalogParams(t)
	basics := 0
	for _, s := range f.Skills {
		c := s.contract()
		got, err := ManaCost(p, c)
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		if got != s.Mana {
			t.Errorf("%s: mana %d, want %d", s.ID, got, s.Mana)
		}
		if s.Route == RouteBasic {
			basics++
		}
	}
	if len(f.Skills) != 32 || basics != 4 {
		t.Fatalf("catalog has %d skills and %d basics, want 32 and 4", len(f.Skills), basics)
	}
	if got, _ := ManaCost(p, Contract{SkillID: "soul", Route: RouteSoul, Cooldown: 14000, BudgetCoefficient: 13000}); got != 0 {
		t.Fatalf("soul ability mana %d, want 0", got)
	}
}

// §9.2: each budget item of C has a case (hard control per second, metres,
// super armor and the other light functions, reduction/block/share, HP share).
func TestBudgetCoefficientItems(t *testing.T) {
	p, _ := catalogParams(t)
	cases := []struct {
		name  string
		parts BudgetParts
		want  num.RatioFP
	}{
		{"御剑突进 0.7+6米+12%HP盾+霸体", BudgetParts{Damage: 7000, Displacement: 6000, MaxHPRatio: 1200, Light: 1}, 40000},
		{"追魂剑 1.1+7米", BudgetParts{Damage: 11000, Displacement: 7000}, 18000},
		{"镇岳击 1.2+0.6秒震慑", BudgetParts{Damage: 12000, HardControl: 600}, 18000},
		{"破阵冲 0.8+4米+霸体", BudgetParts{Damage: 8000, Displacement: 4000, Light: 1}, 15000},
		{"不动壁 自盾12%+格挡+队友盾8%", BudgetParts{MaxHPRatio: 2000, Heavy: 1}, 50000},
		{"震脉反击 1.6+击退", BudgetParts{Damage: 16000, Light: 1}, 19000},
		{"回春术 1.2+5%HP+净化", BudgetParts{HealShield: 12000, MaxHPRatio: 500, Light: 1}, 25000},
		{"封脉术 1.0+禁疗", BudgetParts{Damage: 10000, Light: 1}, 13000},
		{"还阳印 10%HP盾+受疗提升", BudgetParts{MaxHPRatio: 1000, Light: 1}, 23000},
		{"缚灵术 0.8+0.8秒定身", BudgetParts{Damage: 8000, HardControl: 800}, 16000},
		{"兽印追猎 1.1+标记", BudgetParts{Damage: 11000, Light: 1}, 14000},
		{"风缚场 1.0+减速", BudgetParts{Damage: 10000, Light: 1}, 13000},
		{"御风步 4.5米", BudgetParts{Displacement: 4500}, 4500},
		{"乘风返影 6米", BudgetParts{Displacement: 6000}, 6000},
		{"金身诀 减伤", BudgetParts{Heavy: 1}, 10000},
		{"承山护 伤害分担", BudgetParts{Heavy: 1}, 10000},
	}
	for _, c := range cases {
		if got := BudgetCoefficient(p, c.parts); got != c.want {
			t.Errorf("%s: C = %d, want %d", c.name, got, c.want)
		}
	}
}

// §4.1 and §4.3: skills outside the suggested ranges fail unless registered;
// the seven registered rows pass.
func TestBudgetCheck(t *testing.T) {
	p, f := catalogParams(t)
	ex := exceptions(f)
	for _, s := range f.Skills {
		if err := BudgetCheck(p, s.contract(), ex); err != nil {
			t.Errorf("%s: %v", s.ID, err)
		}
	}
	registered := map[string]bool{}
	for _, e := range ex {
		registered[string(e.SkillID)] = true
	}
	outOfRange := 0
	for _, s := range f.Skills {
		if registered[s.ID] && BudgetCheck(p, s.contract(), nil) != nil {
			outOfRange++
		}
	}
	if outOfRange < 6 {
		t.Errorf("only %d registered skills actually fall outside the ranges", outOfRange)
	}
	strong := skillIn(t, f, "QMJ-A1")
	strong.Coefficient = 25000
	if err := BudgetCheck(p, strong, ex); !errors.Is(err, ErrBudget) {
		t.Errorf("unregistered 2.5 high-frequency skill: %v", err)
	}
	long := skillIn(t, f, "QMJ-S1")
	long.Displacement = 7000
	if err := BudgetCheck(p, long, ex); !errors.Is(err, ErrBudget) {
		t.Errorf("unregistered 7 m displacement: %v", err)
	}
	shield := skillIn(t, f, "ZYW-J1")
	shield.SelfShield = 1300
	if err := BudgetCheck(p, shield, ex); !errors.Is(err, ErrBudget) {
		t.Errorf("unregistered 13%% self shield: %v", err)
	}
	if err := BudgetCheck(p, Contract{SkillID: "x", BudgetClass: "NOPE"}, nil); err == nil {
		t.Error("unknown budget class accepted")
	}
}

func skillIn(t *testing.T, f catalogFile, id string) Contract {
	t.Helper()
	for _, s := range f.Skills {
		if s.ID == id {
			return s.contract()
		}
	}
	t.Fatalf("no skill %s", id)
	return Contract{}
}

type buildsFile struct {
	Builds []struct {
		Name            string   `json:"name"`
		Basic           string   `json:"basic"`
		BasicIntervalMS int64    `json:"basic_interval_ms"`
		AttackFactorFP  int64    `json:"attack_factor_fp"`
		BaseMP          int64    `json:"base_mp"`
		GlobalFP        int64    `json:"global_fp"`
		Bar             []string `json:"bar"`
		Mods            []struct {
			Skill    string `json:"skill"`
			GroupBPS int64  `json:"damage_group_bps"`
			FactorFP int64  `json:"factor_fp"`
			CastsFP  int64  `json:"casts_fp"`
			PeriodMS int64  `json:"period_ms"`
			Without  bool   `json:"without_state"`
		} `json:"mods"`
		Extras []struct {
			Name     string `json:"name"`
			CoefFP   int64  `json:"coef_fp"`
			CastsFP  int64  `json:"casts_fp"`
			PeriodMS int64  `json:"period_ms"`
		} `json:"extras"`
		WantCoef       float64 `json:"want_coef"`
		WantWithAttack float64 `json:"want_with_attack"`
		WantRatio      float64 `json:"want_ratio"`
		WantExhaustS   float64 `json:"want_exhaust_s"`
		ExhaustTolS    float64 `json:"exhaust_tol_s"`
	} `json:"builds"`
	Sets map[string]struct {
		AttackBPS   int64 `json:"attack_bps"`
		SkillGroups []struct {
			Skill string `json:"skill"`
			BPS   int64  `json:"bps"`
		} `json:"skill_groups"`
		AttackSpeedBPS       int64   `json:"attack_speed_bps"`
		AttackSpeedUptimeBPS int64   `json:"attack_speed_uptime_bps"`
		WantWithAttack       float64 `json:"want_with_attack"`
		WantRatio            float64 `json:"want_ratio"`
	} `json:"sets"`
}

type namedBuild struct {
	name    string
	in      EfficiencyInput
	baseMP  int64
	coef    float64
	withAtk float64
	ratio   float64
	exhaust float64
	tol     float64
}

func loadBuilds(t *testing.T) ([]namedBuild, buildsFile) {
	t.Helper()
	var f buildsFile
	loadJSON(t, "testdata/builds.json", &f)
	var out []namedBuild
	for _, b := range f.Builds {
		in := EfficiencyInput{
			Basic: build.SkillID(b.Basic), BasicInterval: num.Millis(b.BasicIntervalMS),
			AttackFactor: num.RatioFP(b.AttackFactorFP), Global: num.RatioFP(b.GlobalFP),
		}
		for _, s := range b.Bar {
			in.Bar = append(in.Bar, build.SkillID(s))
		}
		for _, m := range b.Mods {
			in.Mods = append(in.Mods, EffModifier{Skill: build.SkillID(m.Skill), DamageGroup: num.BPS(m.GroupBPS), Factor: num.RatioFP(m.FactorFP), Casts: num.RatioFP(m.CastsFP), Period: num.Millis(m.PeriodMS), WithoutState: m.Without})
		}
		for _, e := range b.Extras {
			in.Extras = append(in.Extras, EffTerm{Name: e.Name, Coefficient: num.RatioFP(e.CoefFP), Casts: num.RatioFP(e.CastsFP), Period: num.Millis(e.PeriodMS)})
		}
		out = append(out, namedBuild{b.Name, in, b.BaseMP, b.WantCoef, b.WantWithAttack, b.WantRatio, b.WantExhaustS, b.ExhaustTolS})
	}
	return out, f
}

// §9.1: the eight manuals' sustained coefficient per second matches the table
// within 0.0001 (杀伐 1.8983, 契兽 1.4792); with standard-gear attack the
// ratios to 杀伐 match (契兽 76.1%, 御风 70.1%).
func TestEightManualEfficiency(t *testing.T) {
	p, _ := catalogParams(t)
	builds, _ := loadBuilds(t)
	var sha float64
	results := map[string]Efficiency{}
	for _, b := range builds {
		e, err := ComputeEfficiency(p, b.in)
		if err != nil {
			t.Fatalf("%s: %v", b.name, err)
		}
		results[b.name] = e
		if b.ratio == 1.0 {
			sha = e.WithAttack
		}
		if math.Abs(e.CoefPerSecond-b.coef) > 0.0001 {
			t.Errorf("%s: coefficient/s %.5f, want %.4f", b.name, e.CoefPerSecond, b.coef)
		}
		if math.Abs(e.WithAttack-b.withAtk) > 0.0001 {
			t.Errorf("%s: with attack %.5f, want %.4f", b.name, e.WithAttack, b.withAtk)
		}
		var sum float64
		for _, c := range e.Contributions {
			sum += c.PerSecond
		}
		if math.Abs(sum-e.CoefPerSecond) > 1e-9 {
			t.Errorf("%s: contributions sum %.6f, total %.6f", b.name, sum, e.CoefPerSecond)
		}
	}
	for _, b := range builds {
		if r := results[b.name].WithAttack / sha; math.Abs(r-b.ratio) > 0.0006 {
			t.Errorf("%s: ratio %.4f, want %.3f", b.name, r, b.ratio)
		}
	}
}

// 04 §6.2 (DEC-2026-091): casting without the consumed state uses the skill
// table's reduction; a skill without one cannot be cast that way.
func TestEfficiencyWithoutState(t *testing.T) {
	p, _ := catalogParams(t)
	in := EfficiencyInput{Basic: "ZYW-A0", BasicInterval: 900, Bar: []build.SkillID{"ZYW-X2"}}
	full, err := ComputeEfficiency(p, in)
	if err != nil {
		t.Fatal(err)
	}
	in.Mods = []EffModifier{{Skill: "ZYW-X2", WithoutState: true}}
	reduced, err := ComputeEfficiency(p, in)
	if err != nil {
		t.Fatal(err)
	}
	if d := full.CoefPerSecond - reduced.CoefPerSecond; math.Abs(d-1.6*0.2/18) > 1e-9 {
		t.Errorf("without counter lowers 震脉反击 by %.6f/s, want 1.6×20%%/18", d)
	}
	in = EfficiencyInput{Basic: "ZYW-A0", BasicInterval: 900, Bar: []build.SkillID{"ZYW-A3"},
		Mods: []EffModifier{{Skill: "ZYW-A3", WithoutState: true}}}
	if _, err := ComputeEfficiency(p, in); !errors.Is(err, ErrInvalidContract) {
		t.Errorf("without_state on a skill with no reduction: %v, want ErrInvalidContract", err)
	}
}

// §9.1: with the class sets the ratios are 72.6% (契兽) and 66.0% (御风).
func TestEfficiencyWithClassSets(t *testing.T) {
	p, _ := catalogParams(t)
	builds, f := loadBuilds(t)
	with := map[string]float64{}
	for _, b := range builds {
		set, ok := f.Sets[b.name]
		if !ok {
			continue
		}
		in := b.in
		in.Set = SetBonus{Attack: num.BPS(set.AttackBPS), AttackSpeed: num.BPS(set.AttackSpeedBPS), AttackSpeedUptime: num.BPS(set.AttackSpeedUptimeBPS)}
		for _, g := range set.SkillGroups {
			in.Set.SkillGroups = append(in.Set.SkillGroups, SkillGroupBonus{Skill: build.SkillID(g.Skill), Bonus: num.BPS(g.BPS)})
		}
		e, err := ComputeEfficiency(p, in)
		if err != nil {
			t.Fatal(err)
		}
		with[b.name] = e.WithAttack
		if set.WantWithAttack > 0 && math.Abs(e.WithAttack-set.WantWithAttack) > 0.001 {
			t.Errorf("%s with set: %.4f, want %.3f", b.name, e.WithAttack, set.WantWithAttack)
		}
	}
	for name, set := range f.Sets {
		if set.WantRatio == 0 {
			continue
		}
		if r := with[name] / with["青冥·杀伐"]; math.Abs(r-set.WantRatio) > 0.0006 {
			t.Errorf("%s set ratio %.4f, want %.3f", name, r, set.WantRatio)
		}
	}
}

// §9.2: every standard build at full rhythm lasts at least 60 s on mana; the
// exhaustion times match the sustain table.
func TestManaSustainTable(t *testing.T) {
	p, _ := catalogParams(t)
	builds, _ := loadBuilds(t)
	for _, b := range builds {
		s, err := ManaSustain(p, SustainInput{Bar: b.in.Bar, Mods: b.in.Mods, BaseMP: b.baseMP})
		if err != nil {
			t.Fatalf("%s: %v", b.name, err)
		}
		if b.exhaust < 0 {
			if s.Exhausts {
				t.Errorf("%s: exhausts after %.1f s, want never", b.name, s.ExhaustSeconds)
			}
			continue
		}
		if !s.Exhausts || math.Abs(s.ExhaustSeconds-b.exhaust) > b.tol {
			t.Errorf("%s: exhaust %.2f s (%v), want %.1f±%.2f", b.name, s.ExhaustSeconds, s.Exhausts, b.exhaust, b.tol)
		}
		if s.ExhaustSeconds < 60 {
			t.Errorf("%s: exhausts before 60 s", b.name)
		}
	}
}

// §10.1: single-skill static metrics.
func TestSkillStatic(t *testing.T) {
	p, f := catalogParams(t)
	m, err := SkillStatic(p, skillIn(t, f, "QMJ-A1"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Single != 1.6 || math.Abs(m.LongTerm-0.32) > 1e-12 || m.Peak3s != 1.6 || m.ManaPerMinute != 72 {
		t.Fatalf("破军斩 %+v", m)
	}
	m, _ = SkillStatic(p, skillIn(t, f, "WLY-A1")) // CD 6 s: one cast in 3 s
	if m.Peak3s != 1.2 {
		t.Fatalf("扑袭 peak %v", m.Peak3s)
	}
	fast := Contract{SkillID: "fast", Route: RouteCore, Coefficient: 10000, Cooldown: 1500, BudgetCoefficient: 10000, ChargeCount: 1}
	if m, _ := SkillStatic(p, fast); m.Peak3s != 3 {
		t.Fatalf("1.5 s cooldown peak %v, want 3 casts", m.Peak3s)
	}
	m, _ = SkillStatic(p, skillIn(t, f, "ZYW-A1"))
	if math.Abs(m.ControlCoverage-0.06) > 1e-12 || m.TotalValue != 6 {
		t.Fatalf("镇岳击 control %v total %v", m.ControlCoverage, m.TotalValue)
	}
	m, _ = SkillStatic(p, skillIn(t, f, "QMJ-A2"))
	if math.Abs(m.DisplacementPerMinute-6*60.0/14) > 1e-9 {
		t.Fatalf("突进 displacement per minute %v", m.DisplacementPerMinute)
	}
}
