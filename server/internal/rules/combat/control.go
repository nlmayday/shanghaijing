package combat

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ControlParams are combat_rules.control_dr and interrupt_rules plus the
// status dictionary (06_data/04 §5.4, §5.8; 02_requirements/05 §7).
type ControlParams struct {
	DRSteps                []num.BPS  // control_dr.step_ratios: 100%, 50%, 25%, immune
	DRReset                num.Millis // control_dr.reset_ms_ref after the last control ends
	MinControl             num.Millis // lowest effective duration after tenacity (§10.2)
	InterruptibleWindupMin num.Millis // player skills with windup ≥ this are interruptible
	PlayerCastStability    int        // default_cast_stability.player_ref
	BossCastStability      int        // default_cast_stability.boss_ref
	OnInterruptMPCost      num.BPS    // default_on_interrupt.mp_cost_ratio_bps_ref
	OnInterruptCooldown    num.BPS    // default_on_interrupt.cooldown_ratio_bps_ref
	Statuses               []StatusDef
}

func (c ControlParams) validate() error {
	if len(c.DRSteps) == 0 || c.DRReset <= 0 || c.MinControl < 0 || c.InterruptibleWindupMin < 0 {
		return fmt.Errorf("%w: control DR steps and timings", ErrInvalidParams)
	}
	for _, s := range c.DRSteps {
		if !s.IsProbability() {
			return fmt.Errorf("%w: DR step %d", ErrInvalidParams, s)
		}
	}
	if c.PlayerCastStability < 1 || c.BossCastStability < 1 {
		return fmt.Errorf("%w: cast stability must be positive", ErrInvalidParams)
	}
	if !c.OnInterruptMPCost.IsProbability() || !c.OnInterruptCooldown.IsProbability() {
		return fmt.Errorf("%w: interrupt cost ratios are shares", ErrInvalidParams)
	}
	for i, d := range c.Statuses {
		if err := d.validate(); err != nil {
			return err
		}
		for _, o := range c.Statuses[:i] {
			if o.ID == d.ID {
				return fmt.Errorf("%w: status %s listed twice", ErrInvalidParams, d.ID)
			}
		}
	}
	return nil
}

// DRGroupState tracks one DR group of a target.
type DRGroupState struct {
	Group   string
	Count   int        // controls applied in the current sequence
	LastEnd num.Millis // end of the last applied control of the group
}

// ControlState is the caller-held control state of one target.
type ControlState struct {
	Groups        []DRGroupState
	LastKnockback num.Millis
	HasKnockback  bool
}

// ControlInput is one control landing on a target.
type ControlInput struct {
	StatusID   string
	Base       num.Millis // base control duration
	Tenacity   num.BPS    // target's TENACITY (combat panel, already capped)
	At         num.Millis
	SuperArmor bool // target currently has super armor
}

// Control outcome reasons.
const (
	ReasonSuperArmor      = "SUPER_ARMOR"
	ReasonDRImmune        = "DR_IMMUNE"
	ReasonKnockbackWindow = "KNOCKBACK_WINDOW"
)

// ControlResult is the outcome of ApplyControl.
type ControlResult struct {
	StatusID       string
	Applied        bool
	Immune         bool
	Duration       num.Millis
	Distance       num.Millimetres // knockback distance
	Step           int             // position in the DR sequence (0-based)
	Reason         string
	InterruptPower int // interrupt power produced, judged separately (§7.0)
}

// ApplyControl applies §7.1: duration = base × (1 − tenacity) × DR step,
// floored to whole ms and raised to MinControl. Hard controls, roots,
// silences and disarms each use their DR group; the sequence resets DRReset
// after the group's last control ends. Super armor blocks hard control and
// knockback (but the interrupt power is still reported); DR immunity and
// the knockback window report no interrupt power (ISS-324①). Knockback lands at
// most once per KnockbackWindow and never enters DR. The input state is not
// modified.
func ApplyControl(p Params, in ControlInput, st ControlState) (ControlResult, ControlState, error) {
	st.Groups = slices.Clone(st.Groups)
	r, err := ApplyControlTo(p, in, &st)
	return r, st, err
}

// ApplyControlTo is ApplyControl on a state the caller keeps (the world
// loop's per-entity control state, P2-A02): st is updated in place and
// nothing is allocated once st holds the control's group.
func ApplyControlTo(p Params, in ControlInput, st *ControlState) (ControlResult, error) {
	def, err := p.Control.status(in.StatusID)
	if err != nil {
		return ControlResult{}, err
	}
	r := ControlResult{StatusID: in.StatusID, InterruptPower: def.InterruptPower}
	if in.SuperArmor && def.SuperArmorImmune {
		r.Reason = ReasonSuperArmor
		return r, nil
	}
	if def.Category == CategoryKnockback {
		if st.HasKnockback && in.At < st.LastKnockback+def.KnockbackWindow {
			// ISS-324① (总指挥 2026-12-25): blocked by the window, no interrupt.
			r.Reason, r.InterruptPower = ReasonKnockbackWindow, 0
			return r, nil
		}
		st.LastKnockback, st.HasKnockback = in.At, true
		r.Applied, r.Distance = true, def.KnockbackDistance
		return r, nil
	}
	if def.Stack != StackDRGroup {
		r.Applied, r.Duration = true, in.Base
		return r, nil
	}
	g := st.group(def.DRGroup)
	if g.Count > 0 && in.At >= g.LastEnd+p.Control.DRReset {
		g.Count = 0
	}
	r.Step = g.Count
	if g.Count >= len(p.Control.DRSteps) || p.Control.DRSteps[g.Count] == 0 {
		// ISS-324① (总指挥 2026-12-25): DR immunity stops the interrupt too,
		// so chained controls cannot lock a target out of casting.
		r.Immune, r.Reason, r.InterruptPower = true, ReasonDRImmune, 0
		return r, nil
	}
	ten := min(max(int64(in.Tenacity), 0), num.BPSScale)
	d, err := num.MulDiv(int64(in.Base), (num.BPSScale-ten)*int64(p.Control.DRSteps[g.Count]), num.BPSScale*num.BPSScale, num.Floor)
	if err != nil {
		return ControlResult{}, err
	}
	r.Applied, r.Duration = true, max(num.Millis(d), p.Control.MinControl)
	g.Count++
	g.LastEnd = max(g.LastEnd, in.At+r.Duration)
	return r, nil
}

// group is st's state of DR group name, added when st has none.
func (st *ControlState) group(name string) *DRGroupState {
	for i := range st.Groups {
		if st.Groups[i].Group == name {
			return &st.Groups[i]
		}
	}
	st.Groups = append(st.Groups, DRGroupState{Group: name})
	return &st.Groups[len(st.Groups)-1]
}

// InterruptPowerOf returns the interrupt power a status produces (§7.0:
// hard controls and knockback 2; root, slow and damage 0).
func InterruptPowerOf(p Params, statusID string) int {
	def, err := p.Control.status(statusID)
	if err != nil {
		return 0
	}
	return def.InterruptPower
}

// DefaultInterruptible is the §7.0 default for player skills: windup ≥
// InterruptibleWindupMin, never basic attacks or skills flagged "not
// interrupted by hits".
func DefaultInterruptible(p Params, windup num.Millis, basic, notInterruptedByHits bool) bool {
	return !basic && !notInterruptedByHits && windup >= p.Control.InterruptibleWindupMin
}

// CastPhase is where a cast stands when an interrupt event arrives.
type CastPhase string

// Cast phases.
const (
	PhaseWindup    CastPhase = "WINDUP"
	PhaseCommitted CastPhase = "COMMITTED"
)

// InterruptInput is one interrupt event against a cast.
type InterruptInput struct {
	Phase              CastPhase
	Interruptible      bool
	InterruptImmune    bool
	CastStability      int  // 0 = the default for players or bosses
	Boss               bool // default stability from BossCastStability
	Power              int  // interrupt power of the event
	DamagePct          num.BPS
	AccumulatedDamage  int64 // effective damage taken during the windup
	TargetMaxHP        int64
	AlreadyInterrupted bool // the cast sequence already took an interrupt
	Cost               int64
	BaseCooldown       num.Millis
	// OverrideOnInterrupt: the skill declares its own ratios (§7.0, on_interrupt).
	OverrideOnInterrupt bool
	MPCostRatio         num.BPS
	CooldownRatio       num.BPS
}

// Interrupt reasons (combat.skill.resolved interrupt_reason).
const (
	ReasonInterruptPower     = "INTERRUPT_POWER"
	ReasonDamageThreshold    = "DAMAGE_THRESHOLD"
	ReasonNotInterruptible   = "NOT_INTERRUPTIBLE"
	ReasonAlreadyInterrupted = "ALREADY_INTERRUPTED"
	ReasonInsufficientPower  = "INSUFFICIENT_POWER"
)

// InterruptResult is the outcome of one interrupt event.
type InterruptResult struct {
	Interrupted bool
	Reason      string
	MPCost      int64      // mana spent by the interrupted cast
	Cooldown    num.Millis // cooldown entered
}

// Interrupt judges §7.0: only a WINDUP cast flagged interruptible and not
// interrupt-immune can break, by an event with power ≥ cast stability or by
// a declared damage threshold (accumulated ≥ max HP × pct). Only the first
// successful interrupt of a cast sequence costs resources. Cost and cooldown
// use the skill's declared ratios or the defaults, floored.
func Interrupt(p Params, in InterruptInput) (InterruptResult, error) {
	if in.Cost < 0 || in.BaseCooldown < 0 || in.AccumulatedDamage < 0 || in.TargetMaxHP < 0 {
		return InterruptResult{}, fmt.Errorf("%w: negative interrupt input", ErrInvalidInput)
	}
	if in.Phase != PhaseWindup || !in.Interruptible || in.InterruptImmune {
		return InterruptResult{Reason: ReasonNotInterruptible}, nil
	}
	if in.AlreadyInterrupted {
		return InterruptResult{Reason: ReasonAlreadyInterrupted}, nil
	}
	stability := in.CastStability
	if stability == 0 {
		stability = p.Control.PlayerCastStability
		if in.Boss {
			stability = p.Control.BossCastStability
		}
	}
	reason := ""
	switch {
	case in.Power > 0 && in.Power >= stability:
		reason = ReasonInterruptPower
	case in.DamagePct > 0:
		lhs, ok1 := num.MulChecked(in.AccumulatedDamage, num.BPSScale)
		rhs, ok2 := num.MulChecked(in.TargetMaxHP, int64(in.DamagePct))
		if !ok1 || !ok2 {
			return InterruptResult{}, fmt.Errorf("%w: interrupt threshold overflow", ErrInvalidInput)
		}
		if lhs >= rhs {
			reason = ReasonDamageThreshold
		}
	}
	if reason == "" {
		return InterruptResult{Reason: ReasonInsufficientPower}, nil
	}
	mpRatio, cdRatio := p.Control.OnInterruptMPCost, p.Control.OnInterruptCooldown
	if in.OverrideOnInterrupt {
		mpRatio, cdRatio = in.MPCostRatio, in.CooldownRatio
	}
	mp, err := mpRatio.Apply(in.Cost, num.Floor)
	if err != nil {
		return InterruptResult{}, err
	}
	cd, err := cdRatio.Apply(int64(in.BaseCooldown), num.Floor)
	if err != nil {
		return InterruptResult{}, err
	}
	return InterruptResult{Interrupted: true, Reason: reason, MPCost: mp, Cooldown: num.Millis(cd)}, nil
}
