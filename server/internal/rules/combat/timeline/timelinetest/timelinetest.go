// Package timelinetest loads the timeline package's testdata (kernel.json:
// combat, skill and status-dictionary parameters and the standard anchor;
// manuals.json: the eight manuals' basic attack, standard bar and sect
// mechanics, 02_requirements/04 §5–§8, 23 §5) for tests of other A-line
// packages, e.g. the combat matrix. It is test support only: production
// code never imports it. The loader mirrors timeline's own internal test
// loader, which cannot import this package (import cycle).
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
}

// Manual is one manual of manuals.json as timeline inputs.
type Manual struct {
	Name         string
	Static       float64 // 04 §9.1 coefficient per second
	Basic        skill.Contract
	Bar          []skill.Contract
	Mechanics    timeline.Mechanics
	AssumeTarget []string
	Distance     num.Millimetres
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
// dir/kernel.json (dir is the timeline testdata directory).
func Kernel(t testing.TB, dir string) (timeline.Params, Anchor) {
	t.Helper()
	var f kernelFile
	readJSON(t, filepath.Join(dir, "kernel.json"), &f)
	p := timeline.Params{FormulaVersion: "timeline-test-v1", Step: timeline.StepFromTickHz(f.TickHz), Combat: f.Combat.params(), Skill: f.Skill.params()}
	if err := p.Validate(); err != nil {
		t.Fatalf("timeline params invalid: %v", err)
	}
	a := f.Anchor
	return p, Anchor{AtkMin: a.AtkMin, AtkMax: a.AtkMax, HP: a.HP, Def: a.Def, K: a.K, CritBPS: a.CritBPS, CritMultBPS: a.CritMultBPS,
		MP: a.MP, MPRegenBPS: a.MPRegenBPS, BasicInterval: num.Millis(a.BasicIntervalMS)}
}

// Manuals returns the manuals of dir/manuals.json keyed by name
// (e.g. "百草·毒经").
func Manuals(t testing.TB, dir string) map[string]Manual {
	t.Helper()
	var f manualsFile
	readJSON(t, filepath.Join(dir, "manuals.json"), &f)
	out := map[string]Manual{}
	for _, m := range f.Manuals {
		out[m.Name] = m.manual()
	}
	return out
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

func skillIDs(ss []string) []build.SkillID {
	var out []build.SkillID
	for _, s := range ss {
		out = append(out, build.SkillID(s))
	}
	return out
}

func (m manualJSON) manual() Manual {
	out := Manual{Name: m.Name, Static: m.Static, AssumeTarget: m.AssumeTarget, Distance: num.Millimetres(m.DistanceMM),
		Basic: skill.Contract{SkillID: build.SkillID(m.Basic.ID), Route: skill.RouteBasic, Cooldown: num.Millis(m.Basic.IntervalMS),
			Coefficient: num.RatioFP(m.Basic.CoefFP), ChargeCount: 1}}
	for _, b := range m.Bar {
		out.Bar = append(out.Bar, skill.Contract{SkillID: build.SkillID(b.ID), Route: skill.RouteCore, Cooldown: num.Millis(b.CooldownMS),
			Windup: num.Millis(b.WindupMS), CommitAt: num.Millis(b.WindupMS), Coefficient: num.RatioFP(b.CoefFP), Cost: b.Cost,
			Interruptible: b.Interruptible, MaxTargets: b.MaxTargets, Shape: b.Shape, ChargeCount: 1})
	}
	out.Mechanics = m.Mechanics.mechanics(m)
	return out
}

func (j mechanicsJSON) mechanics(m manualJSON) timeline.Mechanics {
	var out timeline.Mechanics
	for _, r := range j.Resources {
		d := timeline.ResourceDef{Status: r.Status, OnTarget: r.OnTarget, Duration: num.Millis(r.DurationMS),
			TickInterval: num.Millis(r.TickMS), TickCoef: num.RatioFP(r.TickCoefFP)}
		for _, g := range r.Gains {
			d.Gains = append(d.Gains, timeline.GainRule{Skills: skillIDs(g.Skills), HitsPerStack: g.HitsPerStack, Stacks: g.Stacks,
				RequireTarget: g.RequireTarget, OnTakeHitAfter: skillIDs(g.AfterSkills), Window: num.Millis(g.WindowMS),
				WhileBuff: g.WhileBuff, MinDamage: num.BPS(g.MinDamageBPS)})
		}
		for _, c := range r.Consumes {
			d.Consumes = append(d.Consumes, timeline.ConsumeRule{Skill: build.SkillID(c.Skill), Mode: c.Mode, MinStacks: c.MinStacks,
				Group: num.BPS(c.GroupBPS), GroupPerStack: num.BPS(c.GroupPerStack), CoefPerStack: num.RatioFP(c.CoefPerStackFP),
				CoefOverride: num.RatioFP(c.CoefOverFP), Without: num.RatioFP(c.WithoutFP), Require: c.Require})
		}
		out.Resources = append(out.Resources, d)
	}
	for _, c := range j.Cooldowns {
		out.Cooldowns = append(out.Cooldowns, timeline.CooldownRule{OnHit: build.SkillID(c.OnHit), RequireTarget: c.RequireTarget,
			Reduce: build.SkillID(c.Reduce), Amount: num.Millis(c.AmountMS), ICD: num.Millis(c.ICDMS)})
	}
	for _, s := range j.Skills {
		out.Skills = append(out.Skills, timeline.SkillMod{Skill: build.SkillID(s.Skill), SingleTarget: num.RatioFP(s.SingleFP)})
	}
	for _, b := range m.Bar {
		if b.Hits > 1 {
			out.Skills = append(out.Skills, timeline.SkillMod{Skill: build.SkillID(b.ID), Hits: b.Hits})
		}
	}
	for _, d := range j.Distance {
		out.Distance = append(out.Distance, timeline.DistanceBand{Min: num.Millimetres(d.MinMM), Max: num.Millimetres(d.MaxMM), Factor: num.RatioFP(d.FactorFP)})
	}
	j.nodes(&out)
	return out
}

// nodes adds the buffs and the node mana refunds, shields and interrupt
// rules (DEC-2026-089).
func (j mechanicsJSON) nodes(out *timeline.Mechanics) {
	kinds := map[string]attr.ValueKind{"fixed": attr.KindFixed, "ratio": attr.KindRatio} // unset: the kernel default (fixed)
	for _, b := range j.Buffs {
		out.Buffs = append(out.Buffs, timeline.BuffDef{ID: b.ID, Skill: build.SkillID(b.Skill), Status: b.Status, OnTarget: b.OnTarget, OnHit: b.OnHit,
			Stat: attr.StatID(b.Stat), Kind: kinds[b.Kind], Value: b.Value, Duration: num.Millis(b.DurationMS), PVPSelfScale: b.PVPSelfScale,
			RequireTarget: b.RequireTarget})
	}
	for _, r := range j.ManaRefunds {
		out.ManaRefunds = append(out.ManaRefunds, timeline.ManaRefundRule{Status: r.Status, MinStacks: r.MinStacks, MaxMP: num.BPS(r.MaxMPBPS), ICD: num.Millis(r.ICDMS)})
	}
	for _, r := range j.Shields {
		out.Shields = append(out.Shields, timeline.ShieldRule{Skill: build.SkillID(r.Skill), MinTargets: r.MinTargets, AfterBuff: r.AfterBuff, Consume: r.Consume,
			MaxHP: num.BPS(r.MaxHPBPS), Duration: num.Millis(r.DurationMS), ICD: num.Millis(r.ICDMS)})
	}
	for _, r := range j.Interrupts {
		out.Interrupts = append(out.Interrupts, timeline.InterruptRule{Skill: build.SkillID(r.Skill), MPCost: num.BPS(r.MPCostBPS), Cooldown: num.BPS(r.CooldownBPS)})
	}
}
