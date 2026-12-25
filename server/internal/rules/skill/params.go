package skill

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Errors returned by the skill rules.
var (
	ErrInvalidParams   = errors.New("skill: invalid params")
	ErrInvalidContract = errors.New("skill: invalid skill contract")
	ErrInvalidBar      = errors.New("skill: invalid skill bar")
)

// Routes of a skill row: the fixed basic attack, a core class skill, or the
// manual ID for manual skills (02_requirements/04 §2.1).
const (
	RouteBasic = "BASIC"
	RouteCore  = "CORE"
)

// Params are the skill parameters: cooldown and action floors
// (02_requirements/05 §10.2–§10.4; combat_rules.action_floor_ref), the
// displacement limits (§10.3), the bar rules (02_requirements/04 §2.2,
// §2.4) and the skill table the bar is checked against.
type Params struct {
	FormulaVersion        string
	CooldownReductionCap  num.BPS         // combat cap of COOLDOWN_REDUCTION
	MinCooldown           num.Millis      // global cooldown floor
	AttackSpeedCap        num.BPS         // combat cap of ATTACK_SPEED
	BasicIntervalFloor    num.Millis      // basic attack interval floor
	MaxDisplacement       num.Millimetres // single displacement
	FinisherDisplacement  num.Millimetres // authorised finisher displacement
	TelegraphSelfRadius   num.Millimetres // ring around a monster caster with no hit shape (telegraph.self_radius_m)
	MaxResource           int64           // highest reachable resource (MP combat cap)
	CDRExemptGroups       []string        // cooldown groups that ignore reduction
	SlotUnlockNodes       []build.Node    // node unlocking each class active slot, ascending
	CurrentManualMax      int             // skills of the current manual on the bar
	OtherManualShallowMax int             // shallow skills of the other manual on the bar
	Skills                []Contract      // skill table
	Mana                  ManaParams      // mana cost formula and sustain (P0-A08)
	Budget                BudgetParams    // suggested ranges and function limits (P0-A08)
}

// Validate checks the parameters and every skill row.
func (p Params) Validate() error {
	switch {
	case p.FormulaVersion == "":
		return fmt.Errorf("%w: formula version required", ErrInvalidParams)
	case !p.CooldownReductionCap.IsProbability() || p.AttackSpeedCap < 0:
		return fmt.Errorf("%w: caps", ErrInvalidParams)
	case p.MinCooldown < 0 || p.BasicIntervalFloor <= 0:
		return fmt.Errorf("%w: floors", ErrInvalidParams)
	case p.MaxDisplacement < 0 || p.FinisherDisplacement < p.MaxDisplacement:
		return fmt.Errorf("%w: displacement limits", ErrInvalidParams)
	case p.MaxResource < 0 || p.CurrentManualMax < 1 || p.OtherManualShallowMax < 0:
		return fmt.Errorf("%w: resource or bar limits", ErrInvalidParams)
	case len(p.SlotUnlockNodes) == 0 || !slices.IsSorted(p.SlotUnlockNodes):
		return fmt.Errorf("%w: slot unlock nodes must be ascending", ErrInvalidParams)
	}
	for i, c := range p.Skills {
		if err := ValidateContract(p, c); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidParams, err)
		}
		for _, o := range p.Skills[:i] {
			if o.SkillID == c.SkillID {
				return fmt.Errorf("%w: skill %s listed twice", ErrInvalidParams, c.SkillID)
			}
		}
	}
	if err := p.Mana.validate(); err != nil {
		return err
	}
	return p.Budget.validate()
}

// ValidateContract checks one contract (06_data/04 §5.3): a monotonic
// timeline (windup ≤ commit point, non-negative recovery and cooldown),
// non-negative ranges, a cost reachable within the resource, one charge
// (DEC-2026-069) and the displacement limits of 02_requirements/05 §10.3.
func ValidateContract(p Params, c Contract) error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s: %s", ErrInvalidContract, c.SkillID, fmt.Sprintf(format, args...))
	}
	switch {
	case c.SkillID == "":
		return fmt.Errorf("%w: empty skill ID", ErrInvalidContract)
	case c.Windup < 0 || c.CommitAt < c.Windup || c.Recovery < 0:
		return bad("timeline windup %d, commit %d, recovery %d", c.Windup, c.CommitAt, c.Recovery)
	case c.Cooldown < 0 || c.MinCooldown < 0:
		return bad("negative cooldown")
	case c.Range < 0 || c.Radius < 0 || c.Length < 0 || c.Width < 0 || c.AngleDeg < 0 || c.AngleDeg > 360 || c.MaxTargets < 0:
		return bad("negative or out-of-range geometry")
	case c.Cost < 0 || c.Cost > p.MaxResource:
		return bad("cost %d outside [0, %d]", c.Cost, p.MaxResource)
	case c.ChargeCount != 1:
		return bad("charge count %d, must be 1", c.ChargeCount)
	case c.Displacement < 0:
		return bad("negative displacement")
	}
	limit := p.MaxDisplacement
	if c.IsFinisher && c.LongDisplacement {
		limit = p.FinisherDisplacement
	}
	if c.Displacement > limit {
		return bad("displacement %d above %d", c.Displacement, limit)
	}
	return nil
}

// Movement rules the kernel displaces with (skills.movement_rule;
// DEC-2026-140②).
const (
	MovementDash         = "DASH"           // along the aim, at most DashLimit
	MovementDashToTarget = "DASH_TO_TARGET" // to one body radius in front of the target
)

// DashLimit is how far a displacement skill moves (05 §10.3): its
// displacement_m within the single displacement limit, or within the
// finisher limit when it is authorised a long displacement; the limit
// itself when the skill gives no distance.
func DashLimit(p Params, c Contract) num.Millimetres {
	limit := p.MaxDisplacement
	if c.LongDisplacement {
		limit = p.FinisherDisplacement
	}
	if c.Displacement > 0 && (limit <= 0 || c.Displacement < limit) {
		limit = c.Displacement
	}
	return limit
}

func (p Params) skill(id build.SkillID) (Contract, bool) {
	for _, c := range p.Skills {
		if c.SkillID == id {
			return c, true
		}
	}
	return Contract{}, false
}

// FinalCooldown is §10.4:
// max(base × (1 − min(reduction, cap)), skill minimum, global floor).
// Exempt cooldown groups ignore reduction. Milliseconds are floored.
func FinalCooldown(p Params, c Contract, reduction num.BPS) num.Millis {
	r := min(max(reduction, 0), p.CooldownReductionCap)
	if slices.Contains(p.CDRExemptGroups, c.CooldownGroup) && c.CooldownGroup != "" {
		r = 0
	}
	d, _ := num.BPS(num.BPSScale-r).Apply(int64(c.Cooldown), num.Floor)
	return max(num.Millis(d), c.MinCooldown, p.MinCooldown)
}

// CooldownEnd records the absolute cooldown end at the commit point (§10.4);
// later changes to reduction do not touch a recorded end.
func CooldownEnd(p Params, c Contract, reduction num.BPS, commitAt num.Millis) num.Millis {
	return commitAt + FinalCooldown(p, c, reduction)
}

// CooldownReady reports whether a recorded cooldown has ended at now.
func CooldownReady(end, now num.Millis) bool { return now >= end }

// BasicInterval is §10.4:
// max(base / (1 + min(attack speed, cap)), floor, animation commit floor).
// Milliseconds are floored.
func BasicInterval(p Params, base num.Millis, attackSpeed num.BPS, animationFloor num.Millis) num.Millis {
	as := min(max(attackSpeed, 0), p.AttackSpeedCap)
	d, _ := num.MulDiv(int64(base), num.BPSScale, num.BPSScale+int64(as), num.Floor)
	return max(num.Millis(d), p.BasicIntervalFloor, animationFloor)
}
