package timeline

import (
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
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

// ResourceDef is one status the mechanics apply and read: a school resource
// (破绽, 剑气, 反击, 协同), a mark (兽印), an area presence (毒雾) or a DOT
// (毒蚀). Status is its status dictionary ID (combat.ControlParams.Statuses):
// category, stack rule and max stacks come from that row, and stacking,
// consumption, expiry and DOT ticks go through the kernel (combat.StackStatus,
// ConsumeStatus, EndStatuses, NewDot, RefreshDot, DotTick; architecture §5
// rule D1, §6). Duration and the Tick fields are the applying effect's
// duration_ms, tick_interval_ms, coefficient_fp and flat_value (per layer);
// a DOT-category status needs both a duration and a tick interval.
type ResourceDef struct {
	Status       string
	OnTarget     bool       // lives on the target, per attacker; else on the owner
	Duration     num.Millis // refreshed on every gain; 0 = no expiry
	Gains        []GainRule
	Consumes     []ConsumeRule
	TickInterval num.Millis  // DOT tick interval
	TickCoef     num.RatioFP // DOT coefficient per layer
	TickFlat     int64       // DOT flat damage per layer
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

// validate checks the mechanics against the status dictionary and returns
// the dictionary row of each resource, in order.
func (m Mechanics) validate(p combat.Params) ([]combat.StatusDef, error) {
	defs := make([]combat.StatusDef, 0, len(m.Resources))
	for _, r := range m.Resources {
		def, err := combat.LookupStatus(p, r.Status)
		if err != nil {
			return nil, fmt.Errorf("timeline: resource %q: %w", r.Status, err)
		}
		dot := def.Category == combat.CategoryDOT
		if dot != (r.TickInterval > 0) || (dot && r.Duration <= 0) {
			return nil, fmt.Errorf("%w: resource %q: a DOT status needs a duration and a tick interval, other statuses neither tick", ErrInvalid, r.Status)
		}
		defs = append(defs, def)
	}
	return defs, nil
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

// never is the expiry of a status without a duration.
const never = num.Millis(math.MaxInt64)

// maxStacks is the most layers a status holds: its max stacks for LAYERS,
// one for every other stack rule.
func maxStacks(def combat.StatusDef) int {
	if def.Stack == combat.StackLayers {
		return def.MaxStacks
	}
	return 1
}

// counterKey locates the hits-per-stack counter of one gain rule.
type counterKey struct {
	status, holder, owner string
	gain                  int
}

// dotState is a DOT instance on its holder and the ticks already resolved.
type dotState struct {
	d      combat.DotInstance
	ticked int64
}

func holderOf(d ResourceDef, owner, target *unit) *unit {
	if d.OnTarget {
		return target
	}
	return owner
}

func findStatus(cur []combat.ActiveStatus, id, source string) int {
	for i := range cur {
		if cur[i].StatusID == id && cur[i].Source == source {
			return i
		}
	}
	return -1
}

func findDot(cur []dotState, id, source string) int {
	for i := range cur {
		if cur[i].d.StatusID == id && cur[i].d.Source == source {
			return i
		}
	}
	return -1
}

// stacks returns the layers of owner's resource i on its holder; assumed
// target resources are at max.
func (r *runState) stacks(owner *unit, i int, target *unit) int {
	d, def := owner.c.Mechanics.Resources[i], owner.defs[i]
	if d.OnTarget && r.assumed[d.Status] {
		return maxStacks(def)
	}
	h := holderOf(d, owner, target)
	if h == nil {
		return 0
	}
	j := findStatus(h.statuses, d.Status, owner.c.ID)
	switch {
	case j < 0:
		return 0
	case def.Stack != combat.StackLayers:
		return 1
	}
	return h.statuses[j].Stacks
}

// has reports whether target carries status id applied by owner.
func (r *runState) has(owner, target *unit, id string) bool {
	for i, d := range owner.c.Mechanics.Resources {
		if d.Status == id {
			return r.stacks(owner, i, target) > 0
		}
	}
	return target != nil && r.assumed[id]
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
