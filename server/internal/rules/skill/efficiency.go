package skill

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// EffModifier carries the manual-node and mechanic terms of one bar skill
// in the static efficiency (02_requirements/04 §9.1): DamageGroup adds to
// the skill's output group, Factor multiplies independently (e.g. 70% on a
// single target), Casts per Period overrides the cast rate (zero values mean
// 0, ×1.0, one cast, one cooldown). WithoutState casts the skill at full
// rhythm without the state it consumes, at the skill's WithoutStateFactor
// (震脉反击 on cooldown at 80%, its counters spent elsewhere: 04 §6.2,
// DEC-2026-091).
type EffModifier struct {
	Skill        build.SkillID
	DamageGroup  num.BPS
	Factor       num.RatioFP
	Casts        num.RatioFP
	Period       num.Millis
	WithoutState bool
}

// EffTerm is a per-second term that is not a bar cast (coordination,
// counter attacks, DOT layers): Coefficient × Casts per Period.
type EffTerm struct {
	Name        string
	Coefficient num.RatioFP
	Casts       num.RatioFP
	Period      num.Millis
}

// SkillGroupBonus is a set's output-group bonus on one skill.
type SkillGroupBonus struct {
	Skill build.SkillID
	Bonus num.BPS
}

// SetBonus is the class set part of a static efficiency: attack bonus,
// per-skill output-group bonuses and an attack-speed bonus with its uptime.
type SetBonus struct {
	Attack            num.BPS
	SkillGroups       []SkillGroupBonus
	AttackSpeed       num.BPS
	AttackSpeedUptime num.BPS
}

// EfficiencyInput is one build for the static efficiency calculator.
type EfficiencyInput struct {
	Basic         build.SkillID
	BasicInterval num.Millis
	Bar           []build.SkillID
	Mods          []EffModifier
	Extras        []EffTerm
	Global        num.RatioFP // multiplier on everything (e.g. range bonus); 0 = 1.0
	AttackFactor  num.RatioFP // standard-gear attack relative to the anchor
	Set           SetBonus
}

// Contribution is one term of an efficiency, per second.
type Contribution struct {
	Name      string
	PerSecond float64
}

// Efficiency is the static sustained output of a build.
type Efficiency struct {
	CoefPerSecond float64 // attack coefficient per second
	WithAttack    float64 // × standard-gear attack × (1 + set attack)
	Contributions []Contribution
}

func orOne(r num.RatioFP) float64 {
	if r == 0 {
		return 1
	}
	return r.Float64()
}

func (in EfficiencyInput) mod(id build.SkillID) EffModifier {
	for _, m := range in.Mods {
		if m.Skill == id {
			return m
		}
	}
	return EffModifier{Skill: id}
}

func (s SetBonus) group(id build.SkillID) int64 {
	var b int64
	for _, g := range s.SkillGroups {
		if g.Skill == id {
			b += int64(g.Bonus)
		}
	}
	return b
}

// rate returns casts per second of a bar skill.
func rate(c Contract, m EffModifier) (float64, error) {
	period := m.Period
	if period == 0 {
		period = c.Cooldown
	}
	if period <= 0 {
		return 0, fmt.Errorf("%w: %s has no cooldown or period for a rate", ErrInvalidContract, c.SkillID)
	}
	return orOne(m.Casts) / (float64(period) / num.MillisPerSecond), nil
}

// withoutStateFactor is the skill's WithoutStateFactor when the build casts it
// without its consumed state, 1.0 otherwise.
func withoutStateFactor(c Contract, m EffModifier) (float64, error) {
	if !m.WithoutState {
		return 1, nil
	}
	if c.WithoutStateFactor <= 0 {
		return 0, fmt.Errorf("%w: %s cast without state but has no without-state factor", ErrInvalidContract, c.SkillID)
	}
	return c.WithoutStateFactor.Float64(), nil
}

// ComputeEfficiency is the static calculator of §9.1: basic coefficient per
// interval (raised by set attack-speed uptime), plus each bar skill's
// coefficient × (1 + output group) × factor × rate, plus the extra terms, all
// × the global multiplier. Coefficients and cooldowns come from the skill
// table, so a changed cooldown or coefficient changes the result.
func ComputeEfficiency(p Params, in EfficiencyInput) (Efficiency, error) {
	g := orOne(in.Global)
	var out Efficiency
	add := func(name string, v float64) {
		v = num.MulF(v, g)
		out.Contributions = append(out.Contributions, Contribution{Name: name, PerSecond: v})
		out.CoefPerSecond += v
	}
	basic, ok := p.skill(in.Basic)
	if !ok || in.BasicInterval <= 0 {
		return Efficiency{}, fmt.Errorf("%w: basic attack %s with interval %d", ErrInvalidContract, in.Basic, in.BasicInterval)
	}
	speed := 1 + num.MulF(in.Set.AttackSpeed.Float64(), in.Set.AttackSpeedUptime.Float64())
	add(string(in.Basic), num.MulF(basic.Coefficient.Float64(), speed)/(float64(in.BasicInterval)/num.MillisPerSecond))
	for _, id := range in.Bar {
		c, ok := p.skill(id)
		if !ok {
			return Efficiency{}, fmt.Errorf("%w: unknown skill %s", ErrInvalidContract, id)
		}
		if c.Coefficient == 0 {
			continue
		}
		m := in.mod(id)
		r, err := rate(c, m)
		if err != nil {
			return Efficiency{}, err
		}
		without, err := withoutStateFactor(c, m)
		if err != nil {
			return Efficiency{}, err
		}
		group := num.BPS(num.BPSScale + int64(m.DamageGroup) + in.Set.group(id)).Float64()
		add(string(id), num.ProductF(c.Coefficient.Float64(), group, orOne(m.Factor), without, r))
	}
	for _, e := range in.Extras {
		if e.Period <= 0 {
			return Efficiency{}, fmt.Errorf("%w: extra term %s without a period", ErrInvalidContract, e.Name)
		}
		add(e.Name, num.MulF(e.Coefficient.Float64(), orOne(e.Casts))/(float64(e.Period)/num.MillisPerSecond))
	}
	out.WithAttack = num.ProductF(out.CoefPerSecond, orOne(in.AttackFactor), num.BPS(num.BPSScale+int64(in.Set.Attack)).Float64())
	return out, nil
}

// SustainInput is one build for the mana sustain check (§9.2).
type SustainInput struct {
	Bar    []build.SkillID
	Mods   []EffModifier // cast-rate overrides shared with the efficiency
	BaseMP int64
}

// Sustain is the full-rhythm mana balance of a build.
type Sustain struct {
	CostPerSecond  float64
	RegenPerSecond float64
	Exhausts       bool
	ExhaustSeconds float64 // max MP / (cost − regen) when Exhausts
}

// ManaSustain computes §9.2's sustain table: each bar skill's ManaCost at
// its full-rhythm rate against BaseMP × BaseRegen per second.
func ManaSustain(p Params, in SustainInput) (Sustain, error) {
	var s Sustain
	for _, id := range in.Bar {
		c, ok := p.skill(id)
		if !ok {
			return Sustain{}, fmt.Errorf("%w: unknown skill %s", ErrInvalidContract, id)
		}
		cost, err := ManaCost(p, c)
		if err != nil {
			return Sustain{}, err
		}
		if cost == 0 {
			continue
		}
		r, err := rate(c, EfficiencyInput{Mods: in.Mods}.mod(id))
		if err != nil {
			return Sustain{}, err
		}
		s.CostPerSecond += num.MulF(float64(cost), r)
	}
	s.RegenPerSecond = num.MulF(float64(in.BaseMP), p.Mana.BaseRegen.Float64())
	if s.CostPerSecond > s.RegenPerSecond {
		s.Exhausts = true
		s.ExhaustSeconds = float64(in.BaseMP) / (s.CostPerSecond - s.RegenPerSecond)
	}
	return s, nil
}

// StaticMetrics are the single-skill static indicators of 02_requirements/04
// §10.1.
type StaticMetrics struct {
	Single                float64 // coefficient of one cast
	LongTerm              float64 // coefficient per second of cooldown
	Peak3s                float64 // coefficient committable within the peak window
	ManaPerMinute         float64
	ControlCoverage       float64 // control seconds per cooldown second
	DisplacementPerMinute float64 // metres per minute at full rhythm
	TotalValue            float64 // coefficient × target cap
}

// SkillStatic computes the §10.1 indicators of one skill.
func SkillStatic(p Params, c Contract) (StaticMetrics, error) {
	mana, err := ManaCost(p, c)
	if err != nil {
		return StaticMetrics{}, err
	}
	coef := c.Coefficient.Float64()
	m := StaticMetrics{Single: coef, Peak3s: coef, TotalValue: num.MulF(coef, float64(max(c.MaxTargets, 1)))}
	if c.Cooldown <= 0 {
		return m, nil
	}
	cdSec := float64(c.Cooldown) / num.MillisPerSecond
	casts, _ := num.DivFloor(int64(p.Mana.PeakWindow), int64(c.Cooldown))
	m.LongTerm = coef / cdSec
	m.Peak3s = num.MulF(coef, float64(1+casts))
	m.ManaPerMinute = float64(mana) * 60 / cdSec
	m.ControlCoverage = float64(c.ControlDuration) / float64(c.Cooldown)
	m.DisplacementPerMinute = float64(c.Displacement) / num.MillimetresPerMetre * 60 / cdSec
	return m, nil
}
