package timeline

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Mechanics describe a combatant's sect mechanics as data (P0-A14): stack
// resources (破绽, 剑气, 反击, 毒蚀, 兽印, 协同, …), cooldown reductions, skill
// modifiers, distance bands and trigger effects. The kernel has no branch
// for any manual; everything below is generic.
type Mechanics struct {
	Resources []ResourceDef
	Cooldowns []CooldownRule
	Skills    []SkillMod
	Distance  []DistanceBand
	Effects   []EffectDef // coefficients of trigger effects (Trigger.EffectID)
}

// ResourceDef is one stack resource (status category SCHOOL_RESOURCE, or a
// target mark): where it lives, how it is gained and consumed.
type ResourceDef struct {
	ID               string
	OnTarget         bool // lives on the target, per attacker; else on the owner
	MaxStacks        int
	Duration         num.Millis // refreshed on every gain; 0 = no expiry
	Gains            []GainRule
	Consumes         []ConsumeRule
	TickInterval     num.Millis  // periodic damage interval (毒蚀)
	TickCoefPerStack num.RatioFP // periodic damage coefficient per stack
}

// GainRule adds stacks. Hit gains: a hit of one of Skills (when the target
// carries RequireTarget, if set) adds Stacks, or one stack per HitsPerStack
// consecutive hits on the same target. Take-hit gains: the owner taking
// effective damage within Window after committing one of OnTakeHitAfter
// adds one stack, once per window.
type GainRule struct {
	Skills         []build.SkillID
	HitsPerStack   int
	Stacks         int
	RequireTarget  string
	OnTakeHitAfter []build.SkillID
	Window         num.Millis
}

// Consume modes.
const (
	ConsumeAll  = "ALL"  // the skill removes every stack
	ConsumeKeep = "KEEP" // the skill only reads the stacks (bonus vs marked targets)
)

// ConsumeRule is what a skill does with a resource when it hits: with at
// least MinStacks (default 1) it adds Group plus GroupPerStack × stacks to
// its output group and may replace its coefficient (CoefPerStack × stacks or
// CoefOverride); below it the coefficient is multiplied by Without (if
// set), and Require keeps the skill from being cast at all.
type ConsumeRule struct {
	Skill         build.SkillID
	Mode          string
	MinStacks     int
	Group         num.BPS
	GroupPerStack num.BPS
	CoefPerStack  num.RatioFP
	CoefOverride  num.RatioFP
	Without       num.RatioFP
	Require       bool
}

// CooldownRule: a hit of OnHit on a target carrying RequireTarget reduces
// Reduce's remaining cooldown by Amount, at most once per ICD.
type CooldownRule struct {
	OnHit         build.SkillID
	RequireTarget string
	Reduce        build.SkillID
	Amount        num.Millis
	ICD           num.Millis
}

// SkillMod modifies one skill: SingleTarget multiplies its damage when it
// hits a single target; Group adds to its output group (set bonuses); Hits
// splits its coefficient into that many hits.
type SkillMod struct {
	Skill           build.SkillID
	SingleTarget    num.RatioFP
	Group           num.BPS
	Hits            int
	HealCoefficient num.RatioFP // self heal on commit: average attack share
	HealMaxHP       num.BPS     // self heal on commit: max HP share
}

// DistanceBand multiplies all damage while the scenario distance lies in
// [Min, Max].
type DistanceBand struct {
	Min, Max num.Millimetres
	Factor   num.RatioFP
}

// EffectDef is the damage coefficient of a trigger effect.
type EffectDef struct {
	ID          string
	Coefficient num.RatioFP
}

func (m Mechanics) validate() error {
	for _, r := range m.Resources {
		if r.ID == "" || r.MaxStacks < 1 {
			return fmt.Errorf("%w: resource %q needs an ID and max stacks", ErrInvalid, r.ID)
		}
	}
	return nil
}

func (m Mechanics) skillMod(id build.SkillID) SkillMod {
	out := SkillMod{Skill: id}
	for _, s := range m.Skills {
		if s.Skill != id {
			continue
		}
		out.Group += s.Group
		if s.SingleTarget != 0 {
			out.SingleTarget = s.SingleTarget
		}
		if s.Hits > 1 {
			out.Hits = s.Hits
		}
		out.HealCoefficient += s.HealCoefficient
		out.HealMaxHP += s.HealMaxHP
	}
	return out
}

func (m Mechanics) effect(id string) (EffectDef, bool) {
	i := slices.IndexFunc(m.Effects, func(e EffectDef) bool { return e.ID == id })
	if i < 0 {
		return EffectDef{}, false
	}
	return m.Effects[i], true
}

// resKey locates one resource instance: on-target resources are kept per
// holder (the target) and owner (the attacker).
type resKey struct {
	id     string
	holder string
	owner  string
}

type resState struct {
	stacks  int
	expires num.Millis // 0 = none
	hits    map[int]int
}

// resources holds every resource instance of a run.
type resources struct {
	m       map[resKey]*resState
	assumed map[string]bool // target resources the scenario treats as always present
}

func (rs *resources) get(k resKey, t num.Millis) *resState {
	s, ok := rs.m[k]
	if !ok {
		s = &resState{hits: map[int]int{}}
		rs.m[k] = s
	}
	if s.expires > 0 && t >= s.expires {
		s.stacks, s.expires = 0, 0
	}
	return s
}

func keyFor(d ResourceDef, owner, target *unit) resKey {
	if d.OnTarget {
		return resKey{id: d.ID, holder: target.c.ID, owner: owner.c.ID}
	}
	return resKey{id: d.ID, holder: owner.c.ID, owner: owner.c.ID}
}

// stacks returns the current stacks; assumed target resources are at max.
func (rs *resources) stacks(d ResourceDef, owner, target *unit, t num.Millis) int {
	if d.OnTarget && rs.assumed[d.ID] {
		return d.MaxStacks
	}
	return rs.get(keyFor(d, owner, target), t).stacks
}

// has reports whether target carries resource id applied by owner.
func (rs *resources) has(owner, target *unit, id string, t num.Millis) bool {
	for _, d := range owner.c.Mechanics.Resources {
		if d.ID == id {
			return rs.stacks(d, owner, target, t) > 0
		}
	}
	return target != nil && rs.assumed[id]
}

// hitMods are the mechanic modifiers of one hit.
type hitMods struct {
	group  int64       // output group bonus, bps
	factor num.RatioFP // multiplier on the coefficient
	coef   num.RatioFP // coefficient override; 0 = the skill's own
}

func (h *hitMods) scale(f num.RatioFP) {
	if f == 0 {
		return
	}
	h.factor, _ = h.factor.Mul(f, num.Floor)
}
