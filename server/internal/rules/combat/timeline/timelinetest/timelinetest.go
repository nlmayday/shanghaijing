// Package timelinetest loads the timeline package's testdata for tests of
// other packages (the combat matrix, shj-sim): kernel.json (combat, skill
// and status-dictionary parameters and the standard anchor) and
// formal_manuals.json, the eight manuals' basic attack, standard bar, sect
// mechanics and 04 §9.1 static coefficient as the formal configuration binds
// them (gamedata/bind, realm 金丹, 04 §9.1 口径). formal_manuals.json is
// generated: gamedata/bind's TestFormalManualsGolden fails when it differs
// from the binding and rewrites it with -update, so the tests cannot drift
// from the configuration (rules may not import gamedata). It is test
// support only: production code never imports it. The timeline package's
// own internal tests read the same files (they cannot import this package).
package timelinetest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// Anchor is the 02_requirements/04 §3 standard anchor of kernel.json.
type Anchor struct {
	AtkMin, AtkMax, HP, Def, K int64
	CritBPS, CritMultBPS       int64
	MP, MPRegenBPS             int64
	BasicInterval              num.Millis
	MoveSpeed                  int64 // CLASS-BASE-STATS-V1 base_move_speed_mm_s
}

// Dummy attack and body of the A14 60 s dummy (P0-A14 测试先行): attack
// fixed without spread or crit, effectively unlimited HP and mana, so
// damage ÷ attack is the 04 §9.1 coefficient.
const (
	DummyAttack  = 10000
	dummyHP      = 1_000_000
	dummyMP      = 300
	dummyMPRegen = 10000
	dummyCritM   = 15000
)

// Striker returns the A14 striker of a manual: the standard bar at full
// rhythm on the fixed body.
func Striker(m Manual, noGap bool) timeline.Combatant {
	return timeline.Combatant{ID: "a", Side: 0,
		Panel: panelOf(map[attr.StatID]int64{attr.StatAtkMin: DummyAttack, attr.StatAtkMax: DummyAttack, attr.StatHPMax: dummyHP,
			attr.StatMPMax: dummyMP, attr.StatMPRegen: dummyMPRegen, attr.StatCritMult: dummyCritM}),
		Anchors:     dummyAnchors,
		BasicAttack: m.Basic, SkillBar: m.Bar, Mechanics: m.Mechanics,
		Policy: timeline.Policy{Kind: timeline.PolicyFullRhythm, IgnoreWindupGaps: noGap}}
}

// WoodDummy is the A14 dummy: zero defense, never dies, swings for 1 at
// the manual's dummy interval.
func WoodDummy(m Manual) timeline.Combatant {
	d := timeline.Combatant{ID: "z", Side: 1, Anchors: dummyAnchors,
		Panel:  panelOf(map[attr.StatID]int64{attr.StatHPMax: 1 << 50, attr.StatAtkMin: 1, attr.StatAtkMax: 1}),
		Policy: timeline.Policy{Kind: timeline.PolicyPriority}}
	if m.DummyInterval > 0 {
		d.BasicAttack = skill.Contract{SkillID: "dummy-hit", Route: skill.RouteBasic, Cooldown: m.DummyInterval, Coefficient: num.RatioOne, ChargeCount: 1}
	}
	return d
}

var dummyAnchors = attr.NodeAnchors{Node: 5, K: 100, Attack: 100, HP: 2000, Defense: 100}

// DummyScenario is the single-target PVE dummy scenario of a manual.
func DummyScenario(m Manual, limit num.Millis) timeline.Scenario {
	return timeline.Scenario{Kind: "dummy", Scene: combat.ScenePVE, TimeLimit: limit, Seed: 1, TargetCount: 1,
		Distance: m.Distance, AssumeTarget: m.AssumeTarget, RuleVersion: "r1", ConfigHash: "cfg"}
}

// Woodpile runs a manual's standard bar on the A14 dummy for limit and
// returns the coefficient per second; noGap is the 04 §9.1 "不计前摇空档"
// mode.
func Woodpile(t testing.TB, p timeline.Params, m Manual, limit num.Millis, noGap bool) float64 {
	t.Helper()
	r, err := timeline.Run(p, DummyScenario(m, limit), []timeline.Combatant{Striker(m, noGap), WoodDummy(m)})
	if err != nil {
		t.Fatalf("%s: %v", m.Name, err)
	}
	for _, b := range r.Breakdown {
		if b.CombatantID == "a" {
			return float64(b.TotalDamage) / DummyAttack / (float64(limit) / num.MillisPerSecond)
		}
	}
	t.Fatalf("%s: no breakdown", m.Name)
	return 0
}

func panelOf(vals map[attr.StatID]int64) attr.Panel {
	stats := map[attr.StatID]attr.StatValue{}
	for _, s := range attr.AllStats() {
		stats[s] = attr.StatValue{Stat: s, Effective: vals[s]}
	}
	return attr.Panel{Version: 1, Layer: attr.LayerCombat, Stats: stats}
}

// Skill returns the basic attack or bar skill with the given ID.
func (m Manual) Skill(id build.SkillID) (skill.Contract, bool) {
	if m.Basic.SkillID == id {
		return m.Basic, true
	}
	for _, c := range m.Bar {
		if c.SkillID == id {
			return c, true
		}
	}
	return skill.Contract{}, false
}

func readJSON(t testing.TB, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// Kernel returns the timeline parameters and the standard anchor of
// dir/kernel.json (dir is the timeline testdata directory); the status
// dictionary also holds the formal rows the manuals use that kernel.json
// does not carry.
func Kernel(t testing.TB, dir string) (timeline.Params, Anchor) {
	t.Helper()
	var f kernelFile
	readJSON(t, filepath.Join(dir, "kernel.json"), &f)
	p := timeline.Params{FormulaVersion: "timeline-test-v1", Step: timeline.StepFromTickHz(f.TickHz), Combat: f.Combat.params(), Skill: f.Skill.params()}
	p.Combat.Control.Statuses = WithStatuses(p.Combat.Control.Statuses, loadFormal(t, dir).Statuses)
	if err := p.Validate(); err != nil {
		t.Fatalf("timeline params invalid: %v", err)
	}
	a := f.Anchor
	return p, Anchor{AtkMin: a.AtkMin, AtkMax: a.AtkMax, HP: a.HP, Def: a.Def, K: a.K, CritBPS: a.CritBPS, CritMultBPS: a.CritMultBPS,
		MP: a.MP, MPRegenBPS: a.MPRegenBPS, BasicInterval: num.Millis(a.BasicIntervalMS), MoveSpeed: a.MoveSpeed}
}

func (c combatJSON) params() combat.Params {
	cp := combat.Params{FormulaVersion: c.FormulaVersion, ConfigHash: c.ConfigHash, StepOrder: combat.StepOrder(), CritCap: num.BPS(c.CritCapBPS)}
	for _, s := range c.Scenes {
		cp.Scenes = append(cp.Scenes, combat.SceneModifier{Scene: combat.SceneType(s.Scene), Damage: num.RatioFP(s.DamageFP), Heal: num.RatioFP(s.HealFP),
			Lifesteal: num.RatioFP(s.LifestealFP), SelfEffect: num.RatioFP(s.SelfEffectFP), RecoveryCap: num.BPS(s.RecoveryCapBPS)})
	}
	h := c.Heal
	cp.Heal = combat.HealParams{RecoveryWindow: num.Millis(h.RecoveryWindowMS), PVPSelfEffect: num.RatioFP(h.PVPSelfEffectFP),
		ShieldSingleCap: num.BPS(h.ShieldSingleCapBPS), ShieldTotalCap: num.BPS(h.ShieldTotalCapBPS),
		LifestealSecondary: num.BPS(h.LifestealSecondaryBPS), AreaFalloffWindow: num.Millis(h.AreaFalloffWindowMS)}
	for _, a := range h.AreaFalloff {
		cp.Heal.AreaFalloff = append(cp.Heal.AreaFalloff, combat.FalloffStep{FromSeq: a.FromSeq, Factor: num.BPS(a.FactorBPS)})
	}
	k := c.Control
	cp.Control = combat.ControlParams{DRReset: num.Millis(k.DRResetMS), MinControl: num.Millis(k.MinControlMS),
		InterruptibleWindupMin: num.Millis(k.InterruptibleWindupMinMS), PlayerCastStability: k.PlayerCastStability,
		BossCastStability: k.BossCastStability, OnInterruptMPCost: num.BPS(k.OnInterruptMPCostBPS), OnInterruptCooldown: num.BPS(k.OnInterruptCooldownBPS)}
	for _, v := range k.DRStepsBPS {
		cp.Control.DRSteps = append(cp.Control.DRSteps, num.BPS(v))
	}
	for _, s := range c.Statuses {
		d := combat.StatusDef{ID: s.ID, Category: combat.StatusCategory(s.Category), Stack: combat.StackRule(s.Stack), Dispel: combat.DispelLevel(s.Dispel),
			DRGroup: s.DRGroup, InterruptPower: s.InterruptPower, SuperArmorImmune: s.SuperArmorImmune, MaxStacks: s.MaxStacks,
			KnockbackDistance: num.Millimetres(s.KnockbackMM), KnockbackWindow: num.Millis(s.KnockbackMS)}
		for _, e := range s.End {
			d.EndRules = append(d.EndRules, combat.EndRule(e))
		}
		cp.Control.Statuses = append(cp.Control.Statuses, d)
	}
	tr := c.Triggers
	cp.Triggers = combat.TriggerParams{MaxDepth: tr.MaxDepth, DefaultICD: num.Millis(tr.DefaultICDMS), MinICD: num.Millis(tr.MinICDMS),
		RatePerWindow: tr.RatePerWindow, RateWindow: num.Millis(tr.RateWindowMS)}
	return cp
}

func (s skillJSON) params() skill.Params {
	return skill.Params{FormulaVersion: s.FormulaVersion, CooldownReductionCap: num.BPS(s.CooldownReductionCapBPS), MinCooldown: num.Millis(s.MinCooldownMS),
		AttackSpeedCap: num.BPS(s.AttackSpeedCapBPS), BasicIntervalFloor: num.Millis(s.BasicIntervalFloorMS),
		MaxDisplacement: num.Millimetres(s.MaxDisplacementMM), FinisherDisplacement: num.Millimetres(s.FinisherDisplacementMM),
		MaxResource: s.MaxResource, SlotUnlockNodes: []build.Node{1}, CurrentManualMax: 1, Mana: skill.ManaParams{BaseRegen: 150, PeakWindow: 3000}}
}
