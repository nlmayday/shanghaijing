package combat

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Heal, shield and recovery steps recorded in HealResult.Steps and
// ShieldResult.Steps, in order (02_requirements/05 §6.1, §6.4, §6.5).
const (
	StepHealTheoretical Step = "heal_theoretical" // formula incl. scene coefficient
	StepHealSelfScale   Step = "heal_self_scale"  // PVP self heal and shield scaling
	StepHealFalloff     Step = "heal_falloff"     // multi-caster area falloff
	StepHealBudget      Step = "heal_budget"      // missing HP and five-second budget
	StepShieldCapacity  Step = "shield_capacity"  // single and total shield caps
)

// FalloffStep is one segment of the multi-caster area-heal falloff: casters
// numbered from FromSeq (1-based) on heal at Factor (§6.4;
// combat_rules.aoe_falloff.thresholds_ref).
type FalloffStep struct {
	FromSeq int
	Factor  num.BPS
}

// HealParams are the recovery parameters of §6.2–§6.5 (combat_rules
// recovery_budget, shield_rules, aoe_falloff and the PVP self scale).
type HealParams struct {
	RecoveryWindow     num.Millis    // recovery_budget.window_ms_ref
	PVPSelfEffect      num.RatioFP   // §6.5 self heal and shield in player combat
	ShieldSingleCap    num.BPS       // one shield, share of target max HP (§10.3)
	ShieldTotalCap     num.BPS       // all shields together (§6.2, §10.3)
	LifestealSecondary num.BPS       // lifesteal efficiency on non-first targets (§6.3)
	AreaFalloffWindow  num.Millis    // aoe_falloff.same_target_window_ms_ref
	AreaFalloff        []FalloffStep // ascending FromSeq, first is 1
}

func (h HealParams) validate() error {
	switch {
	case h.RecoveryWindow <= 0 || h.AreaFalloffWindow <= 0:
		return fmt.Errorf("%w: heal windows must be positive", ErrInvalidParams)
	case h.PVPSelfEffect < 0 || h.PVPSelfEffect > num.RatioOne:
		return fmt.Errorf("%w: PVP self effect %d", ErrInvalidParams, h.PVPSelfEffect)
	case !h.ShieldSingleCap.IsProbability() || !h.ShieldTotalCap.IsProbability() || !h.LifestealSecondary.IsProbability():
		return fmt.Errorf("%w: shield caps and lifesteal efficiency are shares", ErrInvalidParams)
	case len(h.AreaFalloff) == 0 || h.AreaFalloff[0].FromSeq != 1:
		return fmt.Errorf("%w: area falloff must start at source 1", ErrInvalidParams)
	}
	for i := 1; i < len(h.AreaFalloff); i++ {
		if h.AreaFalloff[i].FromSeq <= h.AreaFalloff[i-1].FromSeq || !h.AreaFalloff[i].Factor.IsProbability() {
			return fmt.Errorf("%w: area falloff step %d", ErrInvalidParams, i)
		}
	}
	return nil
}

// RecoveryInput is one recovery spent against a target's budget: a heal,
// lifesteal, potion or kill heal (§6.4).
type RecoveryInput struct {
	Scene             SceneType
	TargetInPVPCombat bool  // CAVE uses the PVP row while true (DEC-2026-050)
	MaxHP             int64 // target's max HP
	Amount            int64 // recovery after formulas, before the budget
	At                num.Millis
}

// budgetScene picks the row whose cap applies: in CAVE a target in player
// combat state uses the PVP row (§6.4, DEC-2026-050).
func (p Params) budgetScene(s SceneType, targetInPVP bool) (SceneModifier, error) {
	if s == SceneCave && targetInPVP {
		s = ScenePVP
	}
	sc, ok := p.scene(s)
	if !ok {
		return SceneModifier{}, fmt.Errorf("%w: scene %q has no modifier row", ErrInvalidInput, s)
	}
	return sc, nil
}

// SpendRecovery grants min(amount, budget left) and returns the window with
// expired entries dropped and the grant appended. The window keeps entries
// with At in (now − window, now]. Excess is lost: no delay, no shield, no
// credit (§6.4). The input window is not modified.
func SpendRecovery(p Params, in RecoveryInput, w RecoveryWindow) (granted, clipped int64, out RecoveryWindow, err error) {
	sc, err := p.budgetScene(in.Scene, in.TargetInPVPCombat)
	if err != nil {
		return 0, 0, w, err
	}
	if in.MaxHP < 0 || in.Amount < 0 {
		return 0, 0, w, fmt.Errorf("%w: negative max HP or amount", ErrInvalidInput)
	}
	budget, err := sc.RecoveryCap.Apply(in.MaxHP, num.Floor)
	if err != nil {
		return 0, 0, w, err
	}
	kept := make([]RecoveryEntry, 0, len(w.Entries)+1)
	var used int64
	for _, e := range w.Entries {
		if e.At > in.At-p.Heal.RecoveryWindow {
			kept = append(kept, e)
			used += e.Amount
		}
	}
	granted = min(in.Amount, max(budget-used, 0))
	if granted > 0 {
		kept = append(kept, RecoveryEntry{At: in.At, Amount: granted})
	}
	return granted, in.Amount - granted, RecoveryWindow{Entries: kept}, nil
}

// AreaHealPotency is the caster-side heal of one tick of a heal area,
// locked when the area is spawned and before any target term (§6.1's
// first factors): floor((average attack × coefficient + base) × (1 + heal
// bonus)), in integers, floored once. Same-skill heal areas covering one
// target are ranked by it: only the highest heals (02_requirements/04 §7.2
// BCD-H1 “多丹修同阵取最高效果”).
func AreaHealPotency(caster attr.Snapshot, coef num.RatioFP, base int64) (int64, error) {
	if coef < 0 || base < 0 {
		return 0, fmt.Errorf("%w: area heal coefficient %d, base %d", ErrInvalidInput, coef, base)
	}
	sum := get(&caster, attr.StatAtkMin) + get(&caster, attr.StatAtkMax)
	scaled, err := num.SafeMul(sum, int64(coef))
	if err != nil {
		return 0, fmt.Errorf("%w: area heal: %w", ErrInvalidInput, err)
	}
	flat, err := num.SafeMul(base, 2*num.RatioScale)
	if err != nil {
		return 0, fmt.Errorf("%w: area heal: %w", ErrInvalidInput, err)
	}
	pre, err := num.SafeAdd(scaled, flat) // ×2×RatioScale
	if err != nil {
		return 0, fmt.Errorf("%w: area heal: %w", ErrInvalidInput, err)
	}
	bonus := max(num.BPSScale+get(&caster, attr.StatHealBonus), 0)
	out, err := num.MulDiv(pre, bonus, 2*num.RatioScale*num.BPSScale, num.Floor)
	if err != nil {
		return 0, fmt.Errorf("%w: area heal: %w", ErrInvalidInput, err)
	}
	return max(out, 0), nil
}

// averageAttack returns (ATK_MIN + ATK_MAX) / 2 as a float.
func averageAttack(s *attr.Snapshot) float64 {
	return float64(get(s, attr.StatAtkMin)+get(s, attr.StatAtkMax)) / 2
}

// selfScale reports whether §6.5 halves a self heal or shield: always in a
// formal battlefield, otherwise while the caster is in player combat state;
// never when the skill row already states the halving.
func selfScale(sc SceneModifier, self, casterInPVP, exempt bool) bool {
	return self && !exempt && (sc.AlwaysSelfScale || casterInPVP)
}

// falloff returns the area-heal factor for a caster's order (§6.4).
func (h HealParams) falloff(seq int) num.BPS {
	f := num.BPS(num.BPSScale)
	for _, s := range h.AreaFalloff {
		if seq >= s.FromSeq {
			f = s.Factor
		}
	}
	return f
}

// ResolveHeal applies §6.1 then §6.5 and §6.4 in order:
//
//	H = (average attack × coefficient + base) × (1 + heal bonus)
//	    × (1 + heal received) × (1 − anti-heal) × scene heal coefficient
//	→ PVP self scaling → area falloff → min(H, missing HP, budget left)
//
// Heals never crit; the effective heal is floored. It returns the updated
// recovery window of the target.
func ResolveHeal(p Params, in HealInput, w RecoveryWindow) (HealResult, RecoveryWindow, error) {
	sc, ok := p.scene(in.Scene)
	if !ok {
		return HealResult{}, w, fmt.Errorf("%w: scene %q has no modifier row", ErrInvalidInput, in.Scene)
	}
	if in.Area && in.SourceSeq < 1 {
		return HealResult{}, w, fmt.Errorf("%w: area heal needs a source order", ErrInvalidInput)
	}
	h := num.MulAddF(averageAttack(&in.Caster), in.Coefficient.Float64(), float64(in.Base))
	h = num.ProductF(h,
		onePlus(get(&in.Caster, attr.StatHealBonus)),
		onePlus(get(&in.Target, attr.StatHealReceived)),
		oneMinus(get(&in.Target, attr.StatAntiHeal)),
		sc.Heal.Float64())
	steps := []StepValue{{StepHealTheoretical, h}}
	if selfScale(sc, in.SelfCast, in.CasterInPVPCombat, in.SelfScaleExempt) {
		h = num.MulF(h, p.Heal.PVPSelfEffect.Float64())
	}
	steps = append(steps, StepValue{StepHealSelfScale, h})
	if in.Area {
		h = num.MulF(h, p.Heal.falloff(in.SourceSeq).Float64())
	}
	steps = append(steps, StepValue{StepHealFalloff, h})
	theoretical, err := num.FloorFloat(max(steps[0].Value, 0))
	if err != nil {
		return HealResult{}, w, fmt.Errorf("%w: heal: %w", ErrInvalidInput, err)
	}
	amount, err := num.FloorFloat(max(h, 0))
	if err != nil {
		return HealResult{}, w, fmt.Errorf("%w: heal: %w", ErrInvalidInput, err)
	}
	wanted := min(amount, max(in.Missing, 0))
	granted, clipped, out, err := SpendRecovery(p, RecoveryInput{
		Scene: in.Scene, TargetInPVPCombat: in.TargetInPVPCombat,
		MaxHP: get(&in.Target, attr.StatHPMax), Amount: wanted, At: in.At,
	}, w)
	if err != nil {
		return HealResult{}, w, err
	}
	steps = append(steps, StepValue{StepHealBudget, float64(granted)})
	return HealResult{
		FormulaVersion:     p.FormulaVersion,
		ConfigHash:         p.ConfigHash,
		CasterPanelVersion: in.Caster.PanelVersion,
		TargetPanelVersion: in.Target.PanelVersion,
		Steps:              steps,
		Raw:                theoretical,
		Effective:          granted,
		Overheal:           amount - wanted,
		BudgetClipped:      clipped,
	}, out, nil
}
