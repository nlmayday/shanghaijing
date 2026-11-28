package skill

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type jsonSkill struct {
	ID               string `json:"id"`
	Owner            string `json:"owner"`
	Route            string `json:"route"`
	UnlockNode       int    `json:"unlock_node"`
	Finisher         bool   `json:"finisher"`
	WindupMS         int64  `json:"windup_ms"`
	CommitAtMS       int64  `json:"commit_at_ms"`
	RecoveryMS       int64  `json:"recovery_ms"`
	CooldownMS       int64  `json:"cooldown_ms"`
	RangeMM          int64  `json:"range_mm"`
	RadiusMM         int64  `json:"radius_mm"`
	CoefficientFP    int64  `json:"coefficient_fp"`
	Cost             int64  `json:"cost"`
	MaxTargets       int    `json:"max_targets"`
	DisplacementMM   int64  `json:"displacement_mm"`
	LongDisplacement bool   `json:"long_displacement"`
	Interruptible    bool   `json:"interruptible"`
	BudgetFP         int64  `json:"budget_coefficient_fp"`
	CooldownGroup    string `json:"cooldown_group"`
}

func (j jsonSkill) contract() Contract {
	return Contract{
		SkillID: build.SkillID(j.ID), Owner: j.Owner, Route: j.Route, UnlockNode: build.Node(j.UnlockNode),
		IsFinisher: j.Finisher, Windup: num.Millis(j.WindupMS), CommitAt: num.Millis(j.CommitAtMS),
		Recovery: num.Millis(j.RecoveryMS), Cooldown: num.Millis(j.CooldownMS), Range: num.Millimetres(j.RangeMM),
		Radius: num.Millimetres(j.RadiusMM), Coefficient: num.RatioFP(j.CoefficientFP), Cost: j.Cost,
		MaxTargets: j.MaxTargets, Displacement: num.Millimetres(j.DisplacementMM), LongDisplacement: j.LongDisplacement,
		Interruptible: j.Interruptible, ChargeCount: 1, ResourceID: "MP", BudgetCoefficient: num.RatioFP(j.BudgetFP),
		CooldownGroup: j.CooldownGroup,
	}
}

type skillsFile struct {
	Params struct {
		FormulaVersion          string   `json:"formula_version"`
		CooldownReductionCapBPS int64    `json:"cooldown_reduction_cap_bps"`
		MinCooldownMS           int64    `json:"min_cooldown_ms"`
		AttackSpeedCapBPS       int64    `json:"attack_speed_cap_bps"`
		BasicIntervalFloorMS    int64    `json:"basic_interval_floor_ms"`
		MaxDisplacementMM       int64    `json:"max_displacement_mm"`
		FinisherDisplacementMM  int64    `json:"finisher_displacement_mm"`
		MaxResource             int64    `json:"max_resource"`
		CDRExemptGroups         []string `json:"cdr_exempt_groups"`
		SlotUnlockNodes         []int    `json:"slot_unlock_nodes"`
		CurrentManualMax        int      `json:"current_manual_max"`
		OtherManualShallowMax   int      `json:"other_manual_shallow_max"`
	} `json:"params"`
	Skills []jsonSkill `json:"skills"`
}

func loadJSON(t testing.TB, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func testParams(t testing.TB) Params {
	t.Helper()
	var f skillsFile
	loadJSON(t, "testdata/skills.json", &f)
	j := f.Params
	p := Params{
		FormulaVersion:        j.FormulaVersion,
		CooldownReductionCap:  num.BPS(j.CooldownReductionCapBPS),
		MinCooldown:           num.Millis(j.MinCooldownMS),
		AttackSpeedCap:        num.BPS(j.AttackSpeedCapBPS),
		BasicIntervalFloor:    num.Millis(j.BasicIntervalFloorMS),
		MaxDisplacement:       num.Millimetres(j.MaxDisplacementMM),
		FinisherDisplacement:  num.Millimetres(j.FinisherDisplacementMM),
		MaxResource:           j.MaxResource,
		CDRExemptGroups:       j.CDRExemptGroups,
		CurrentManualMax:      j.CurrentManualMax,
		OtherManualShallowMax: j.OtherManualShallowMax,
	}
	for _, n := range j.SlotUnlockNodes {
		p.SlotUnlockNodes = append(p.SlotUnlockNodes, build.Node(n))
	}
	for _, s := range f.Skills {
		p.Skills = append(p.Skills, s.contract())
	}
	extendParams(t, &p)
	if err := p.Validate(); err != nil {
		t.Fatalf("params invalid: %v", err)
	}
	return p
}

func skillByID(t testing.TB, p Params, id string) Contract {
	t.Helper()
	for _, c := range p.Skills {
		if string(c.SkillID) == id {
			return c
		}
	}
	t.Fatalf("no skill %s", id)
	return Contract{}
}

// TC-CAP-003: base cooldown 10 s with 35% reduction is capped to 30% → 7 s.
// §10.4: the 0.5 s floor and the skill's own minimum apply.
func TestFinalCooldownTCCAP003(t *testing.T) {
	p := testParams(t)
	c := Contract{SkillID: "x", Cooldown: 10000}
	if got := FinalCooldown(p, c, 3500); got != 7000 {
		t.Fatalf("final cooldown %d, want 7000", got)
	}
	if got := FinalCooldown(p, Contract{SkillID: "x", Cooldown: 600}, 3000); got != 500 {
		t.Fatalf("0.5 s floor: %d", got)
	}
	if got := FinalCooldown(p, Contract{SkillID: "x", Cooldown: 10000, MinCooldown: 9000}, 3000); got != 9000 {
		t.Fatalf("skill minimum: %d", got)
	}
}

// TC-CAP-004: base basic interval 0.8 s with +100% attack speed: formula
// 0.4 s and the action floor 0.4 s.
func TestBasicIntervalTCCAP004(t *testing.T) {
	p := testParams(t)
	if got := BasicInterval(p, 800, 10000, 0); got != 400 {
		t.Fatalf("interval %d, want 400", got)
	}
	if got := BasicInterval(p, 800, 15000, 0); got != 400 {
		t.Fatalf("attack speed above cap: %d, want 400", got)
	}
	if got := BasicInterval(p, 700, 10000, 0); got != 400 {
		t.Fatalf("below floor: %d, want 400", got)
	}
	if got := BasicInterval(p, 1000, 0, 1100); got != 1100 {
		t.Fatalf("animation commit floor: %d, want 1100", got)
	}
	if got := BasicInterval(p, 1000, 3000, 0); got != 769 {
		t.Fatalf("1000/1.3: %d, want 769", got)
	}
}

// §10.4: the cooldown end is recorded at commit as an absolute time; gaining
// or losing reduction later does not change it.
func TestCooldownEndRecordedAtCommit(t *testing.T) {
	p := testParams(t)
	c := Contract{SkillID: "x", Cooldown: 10000}
	end := CooldownEnd(p, c, 2000, 1000)
	if end != 9000 {
		t.Fatalf("end %d, want 9000", end)
	}
	if CooldownReady(end, 8999) || !CooldownReady(end, 9000) {
		t.Fatal("ready check wrong")
	}
	_ = FinalCooldown(p, c, 0) // a later reduction change has no handle on the recorded end
	if end != 9000 {
		t.Fatal("recorded end changed")
	}
}

// §10.4: public, save-group, trigger and consumable cooldowns ignore cooldown
// reduction.
func TestCooldownGroupsIgnoreReduction(t *testing.T) {
	p := testParams(t)
	for _, g := range []string{"PUBLIC", "SAVE", "TRIGGER", "CONSUMABLE"} {
		if got := FinalCooldown(p, Contract{SkillID: "x", Cooldown: 10000, CooldownGroup: g}, 3000); got != 10000 {
			t.Errorf("%s: %d, want 10000", g, got)
		}
	}
}

// Contract validation: monotonic timeline, non-negative ranges, reachable
// resource, displacement limits (6 m; 8 m for authorised finishers).
func TestValidateContract(t *testing.T) {
	p := testParams(t)
	for _, c := range p.Skills {
		if err := ValidateContract(p, c); err != nil {
			t.Errorf("%s: %v", c.SkillID, err)
		}
	}
	base := skillByID(t, p, "QMJ-A1")
	bad := map[string]func(*Contract){
		"commit before windup end": func(c *Contract) { c.CommitAt = c.Windup - 1 },
		"negative windup":          func(c *Contract) { c.Windup, c.CommitAt = -1, 0 },
		"negative recovery":        func(c *Contract) { c.Recovery = -1 },
		"negative cooldown":        func(c *Contract) { c.Cooldown = -1 },
		"negative range":           func(c *Contract) { c.Range = -1 },
		"negative radius":          func(c *Contract) { c.Radius = -1 },
		"angle over 360":           func(c *Contract) { c.AngleDeg = 361 },
		"cost above resource":      func(c *Contract) { c.Cost = 301 },
		"negative cost":            func(c *Contract) { c.Cost = -1 },
		"displacement over 6 m":    func(c *Contract) { c.Displacement = 6001 },
		"charges not 1":            func(c *Contract) { c.ChargeCount = 2 },
		"no ID":                    func(c *Contract) { c.SkillID = "" },
	}
	for name, mut := range bad {
		c := base
		mut(&c)
		if err := ValidateContract(p, c); !errors.Is(err, ErrInvalidContract) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	fin := skillByID(t, p, "QMJ-S2")
	fin.Displacement = 8000
	if err := ValidateContract(p, fin); err != nil {
		t.Errorf("authorised finisher at 8 m: %v", err)
	}
	fin.Displacement = 8001
	if err := ValidateContract(p, fin); err == nil {
		t.Error("authorised finisher above 8 m accepted")
	}
	fin.Displacement, fin.LongDisplacement = 7000, false
	if err := ValidateContract(p, fin); err == nil {
		t.Error("unauthorised 7 m displacement accepted")
	}
}

// Cast stepping: an interrupt during windup resolves nothing; control after
// the commit point does not undo the committed effects.
func TestCastStepping(t *testing.T) {
	p := testParams(t)
	c := skillByID(t, p, "QMJ-S1") // windup and commit at 650, recovery 400
	st := StartCast(c, 1000)
	step := StepCast(c, st, 1400)
	if step.Commit || step.State.Phase != PhaseWindup || step.NextAt != 1650 {
		t.Fatalf("mid windup: %+v", step)
	}
	if out, ok := InterruptCast(step.State, 1500); !ok || StepCast(c, out, 1700).Commit || !StepCast(c, out, 1700).Done {
		t.Fatal("interrupted windup still resolved")
	}
	step = StepCast(c, step.State, 1650)
	if !step.Commit || step.State.Phase != PhaseRecovery || step.NextAt != 2050 {
		t.Fatalf("commit step: %+v", step)
	}
	if _, ok := InterruptCast(step.State, 1700); ok {
		t.Fatal("interrupt accepted after the commit point")
	}
	again := StepCast(c, step.State, 1800)
	if again.Commit {
		t.Fatal("effects committed twice")
	}
	done := StepCast(c, again.State, 2050)
	if !done.Done || done.State.Phase != PhaseDone {
		t.Fatalf("end of recovery: %+v", done)
	}
	jump := StepCast(c, StartCast(c, 0), 5000)
	if !jump.Commit || !jump.Done {
		t.Fatalf("one long step must commit once and finish: %+v", jump)
	}
}

func loadout(node int, manual string, bar ...string) build.Loadout {
	lo := build.Loadout{Node: build.Node(node), Class: "QMJ", Manual: build.ManualID(manual)}
	for _, s := range bar {
		lo.SkillBar = append(lo.SkillBar, build.SkillID(s))
	}
	return lo
}

// §2.2 and §2.4: three class active slots unlocked at nodes 1–3; at most two
// skills of the current manual; at most one shallow skill of the other
// manual; finishers only with their own manual; unlock nodes respected.
func TestValidateBar(t *testing.T) {
	p := testParams(t)
	ok := []build.Loadout{
		loadout(1, "SHA", "QMJ-A1"),
		loadout(3, "SHA", "QMJ-A1", "QMJ-A2", "QMJ-A3"),
		loadout(5, "SHA", "QMJ-S1", "QMJ-S2", "QMJ-Q1"),
		loadout(5, "QING", "QMJ-Q2", "QMJ-S1", "QMJ-A1"),
	}
	for _, lo := range ok {
		if err := ValidateBar(p, lo); err != nil {
			t.Errorf("%v: %v", lo.SkillBar, err)
		}
	}
	bad := map[string]build.Loadout{
		"four slots":              loadout(5, "SHA", "QMJ-A1", "QMJ-A2", "QMJ-A3", "QMJ-S1"),
		"slot not unlocked":       loadout(1, "SHA", "QMJ-A1", "QMJ-A2"),
		"skill not unlocked":      loadout(2, "SHA", "QMJ-A1", "QMJ-A3"),
		"finisher before node 5":  loadout(4, "SHA", "QMJ-S2"),
		"other manual finisher":   loadout(5, "SHA", "QMJ-Q2"),
		"two other-manual skills": loadout(5, "SHA", "QMJ-Q1", "QMJ-Q2", "QMJ-A1"),
		"basic attack in a slot":  loadout(3, "SHA", "QMJ-A0"),
		"duplicate":               loadout(3, "SHA", "QMJ-A1", "QMJ-A1"),
		"unknown skill":           loadout(3, "SHA", "XYZ-A1"),
		"wrong class":             {Node: 3, Class: "ZYW", Manual: "SHA", SkillBar: []build.SkillID{"QMJ-A1"}},
		"manual of another class": loadout(5, "XUE", "QMJ-A1"),
	}
	for name, lo := range bad {
		if err := ValidateBar(p, lo); !errors.Is(err, ErrInvalidBar) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestParamsValidate(t *testing.T) {
	good := testParams(t)
	muts := map[string]func(*Params){
		"version":         func(p *Params) { p.FormulaVersion = "" },
		"cdr cap":         func(p *Params) { p.CooldownReductionCap = 10001 },
		"min cooldown":    func(p *Params) { p.MinCooldown = -1 },
		"floor":           func(p *Params) { p.BasicIntervalFloor = 0 },
		"displacement":    func(p *Params) { p.FinisherDisplacement = p.MaxDisplacement - 1 },
		"slot nodes":      func(p *Params) { p.SlotUnlockNodes = []build.Node{2, 1} },
		"manual limits":   func(p *Params) { p.CurrentManualMax = 0 },
		"bad skill row":   func(p *Params) { p.Skills = append(p.Skills, Contract{}) },
		"duplicate skill": func(p *Params) { p.Skills = append(p.Skills, p.Skills[0]) },
	}
	for name, m := range muts {
		p := good
		p.Skills = append([]Contract(nil), good.Skills...)
		m(&p)
		if p.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
