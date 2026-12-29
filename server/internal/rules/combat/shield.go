package combat

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ShieldInput is one shield application (§6.2).
type ShieldInput struct {
	Caster            attr.Snapshot
	Target            attr.Snapshot
	Scene             SceneType
	Coefficient       num.RatioFP // shield coefficient on average attack
	Flat              int64       // fixed shield
	MaxHPRatio        num.BPS     // share of the target's max HP
	Kind              string      // same kind keeps the higher remaining value
	ID                string
	ExpiresAt         num.Millis
	SelfCast          bool
	CasterInPVPCombat bool // §6.5, DEC-2026-073
	SelfScaleExempt   bool // the skill row already halves in PVP
}

// ShieldResult is the outcome of one shield application.
type ShieldResult struct {
	FormulaVersion     string
	ConfigHash         string
	CasterPanelVersion uint64
	TargetPanelVersion uint64
	Steps              []StepValue
	Raw                int64 // theoretical shield, floored
	Effective          int64 // shield value actually added
	Clipped            int64 // removed by self scaling, caps or a stronger same-kind shield
}

// ResolveShield applies §6.2, §6.5 and §10.3:
//
//	S = (average attack × coefficient + flat + target max HP × ratio) × (1 + shield bonus)
//	→ PVP self scaling → single-shield cap → same kind keeps the higher value
//	→ total capacity (other kinds count against it; the excess is not created)
//
// Shields do not spend the recovery budget. The input state is not modified.
func ResolveShield(p Params, in ShieldInput, target TargetState) (ShieldResult, TargetState, error) {
	sc, ok := p.scene(in.Scene)
	if !ok {
		return ShieldResult{}, target, fmt.Errorf("%w: scene %q has no modifier row", ErrInvalidInput, in.Scene)
	}
	if in.Kind == "" || in.ID == "" {
		return ShieldResult{}, target, fmt.Errorf("%w: shield needs a kind and an ID", ErrInvalidInput)
	}
	maxHP := get(&in.Target, attr.StatHPMax)
	s := num.MulAddF(averageAttack(&in.Caster), in.Coefficient.Float64(), float64(in.Flat))
	s += num.MulF(float64(maxHP), in.MaxHPRatio.Float64())
	s = num.MulF(s, onePlus(get(&in.Caster, attr.StatShieldBonus)))
	steps := []StepValue{{StepHealTheoretical, s}}
	if selfScale(sc, in.SelfCast, in.CasterInPVPCombat, in.SelfScaleExempt) {
		s = num.MulF(s, p.Heal.PVPSelfEffect.Float64())
	}
	steps = append(steps, StepValue{StepHealSelfScale, s})
	raw, err := num.FloorFloat(max(steps[0].Value, 0))
	if err != nil {
		return ShieldResult{}, target, fmt.Errorf("%w: shield: %w", ErrInvalidInput, err)
	}
	amount, err := num.FloorFloat(max(s, 0))
	if err != nil {
		return ShieldResult{}, target, fmt.Errorf("%w: shield: %w", ErrInvalidInput, err)
	}
	single, _ := p.Heal.ShieldSingleCap.Apply(maxHP, num.Floor)
	total, _ := p.Heal.ShieldTotalCap.Apply(maxHP, num.Floor)
	amount = min(amount, single)

	var others, same int64
	out := TargetState{HP: target.HP, Shields: make([]Shield, 0, len(target.Shields)+1)}
	for _, sh := range target.Shields {
		if sh.Kind == in.Kind {
			same = max(same, sh.Remaining)
			continue
		}
		others += sh.Remaining
		out.Shields = append(out.Shields, sh)
	}
	kept := max(same, min(amount, max(total-others, 0)))
	added := kept - same
	expires := in.ExpiresAt
	id := in.ID
	if added == 0 {
		for _, sh := range target.Shields {
			if sh.Kind == in.Kind && sh.Remaining == same {
				expires, id = sh.ExpiresAt, sh.ID
				break
			}
		}
	}
	if kept > 0 {
		out.Shields = append(out.Shields, Shield{ID: id, Kind: in.Kind, Remaining: kept, ExpiresAt: expires})
	}
	steps = append(steps, StepValue{StepShieldCapacity, float64(added)})
	return ShieldResult{
		FormulaVersion:     p.FormulaVersion,
		ConfigHash:         p.ConfigHash,
		CasterPanelVersion: in.Caster.PanelVersion,
		TargetPanelVersion: in.Target.PanelVersion,
		Steps:              steps,
		Raw:                raw,
		Effective:          added,
		Clipped:            raw - added,
	}, out, nil
}

// ApplyBuf holds reusable buffers for ApplyDamageInto. The result's Steps
// and Target.Shields are built in them, so they stay valid until the next
// call with the same buffer.
type ApplyBuf struct {
	Steps   []StepValue
	Shields []Shield
}

// ApplyDamageInto is ApplyDamage building its result in buf (nil: fresh
// slices). The target's shields must not live in buf.
func ApplyDamageInto(p Params, hit HitResult, target TargetState, buf *ApplyBuf) (DamageApplied, error) {
	if hit.Final < 0 || target.HP < 0 {
		return DamageApplied{}, fmt.Errorf("%w: negative damage or HP", ErrInvalidInput)
	}
	var local ApplyBuf
	if buf == nil {
		buf = &local
	}
	if !target.TransferBPS.IsProbability() {
		return DamageApplied{}, fmt.Errorf("%w: transfer ratio %d", ErrInvalidInput, target.TransferBPS)
	}
	share := int64(target.TransferBPS)
	if hit.Transfer {
		share = 0
	}
	transferred, err := num.MulDiv(hit.Final, share, num.BPSScale, num.Floor)
	if err != nil {
		return DamageApplied{}, fmt.Errorf("%w: transfer: %w", ErrInvalidInput, err)
	}
	left := hit.Final - transferred
	steps := append(buf.Steps[:0], StepValue{StepTransfer, float64(left)})
	shields := append(buf.Shields[:0], target.Shields...)
	slices.SortStableFunc(shields, compareShieldExpiry)
	var absorbed int64
	remaining := shields[:0]
	for _, sh := range shields {
		take := min(sh.Remaining, left)
		sh.Remaining -= take
		left -= take
		absorbed += take
		if sh.Remaining > 0 {
			remaining = append(remaining, sh)
		}
	}
	steps = append(steps, StepValue{StepShield, float64(left)})
	hpLoss := min(left, target.HP)
	hp := target.HP - hpLoss
	steps = append(steps, StepValue{StepHP, float64(hpLoss)})
	steps = append(steps, StepValue{StepLifeSave, float64(hpLoss)})
	lethal := hp == 0 && hit.Final > 0
	steps = append(steps, StepValue{StepDeath, float64(boolValue(lethal))})
	buf.Steps, buf.Shields = steps, shields
	return DamageApplied{
		FormulaVersion: p.FormulaVersion,
		ConfigHash:     p.ConfigHash,
		Steps:          steps,
		Raw:            hit.Raw,
		Mitigated:      hit.Mitigated,
		Shielded:       absorbed,
		HPDamage:       hpLoss,
		Transferred:    transferred,
		Critical:       hit.Critical,
		Blocked:        hit.Blocked,
		Lethal:         lethal,
		Target:         TargetState{HP: hp, Shields: remaining},
	}, nil
}

// compareShieldExpiry orders shields by earliest expiry, then ID.
func compareShieldExpiry(a, b Shield) int {
	if a.ExpiresAt != b.ExpiresAt {
		if a.ExpiresAt < b.ExpiresAt {
			return -1
		}
		return 1
	}
	if a.ID < b.ID {
		return -1
	}
	if a.ID > b.ID {
		return 1
	}
	return 0
}

// TransferHit is the hit transferred damage lands as on the protector
// (05 §4.3 转移): the amount as it left the protected target, no crit, no
// block (05 §4.3: 转移伤害不进行格挡判定). ApplyDamage never transfers it again,
// whatever the protector's own TransferBPS (04 §6.2).
// The step is built in buf (nil: a fresh slice).
func TransferHit(p Params, amount int64, buf []StepValue) HitResult {
	amount = max(amount, 0)
	return HitResult{FormulaVersion: p.FormulaVersion, ConfigHash: p.ConfigHash, Raw: amount, Final: amount, Transfer: true,
		Steps: append(buf[:0], StepValue{StepTransfer, float64(amount)})}
}

// ApplyDamage applies a resolved hit to the target (§4.3 after block):
// transfer (TargetState.TransferBPS), shields by earliest expiry, then HP.
// HPDamage is the actual HP lost (overflow beyond current HP excluded); it
// is what lifesteal reads (§6.3). The input state is not modified.
func ApplyDamage(p Params, hit HitResult, target TargetState) (DamageApplied, error) {
	return ApplyDamageInto(p, hit, target, nil)
}

// LifestealInput is one lifesteal from a dealt hit (§6.3).
type LifestealInput struct {
	Attacker      attr.Snapshot
	Scene         SceneType
	HPLoss        int64 // actual HP lost by the target (DamageApplied.HPDamage)
	Basic         bool  // basic attack: BASIC_LIFESTEAL; else SKILL_LIFESTEAL
	Authorised    bool  // skill lifesteal needs an authorised direct skill
	Excluded      bool  // DOT, reflect, environment or derived damage
	TargetOrdinal int   // 0 = first target of a multi-target skill
	Missing       int64 // attacker's missing HP
	AttackerInPVP bool  // budget row in CAVE (DEC-2026-050)
	At            num.Millis
}

// ResolveLifesteal applies §6.3: lifesteal = HP loss × rate × scene
// efficiency × multi-target efficiency, floored, then the attacker's missing
// HP and five-second budget. PVP self scaling does not apply (§6.5).
func ResolveLifesteal(p Params, in LifestealInput, w RecoveryWindow) (HealResult, RecoveryWindow, error) {
	sc, ok := p.scene(in.Scene)
	if !ok {
		return HealResult{}, w, fmt.Errorf("%w: scene %q has no modifier row", ErrInvalidInput, in.Scene)
	}
	rate := get(&in.Attacker, attr.StatBasicLifesteal)
	if !in.Basic {
		rate = get(&in.Attacker, attr.StatSkillLifesteal)
		if !in.Authorised {
			rate = 0
		}
	}
	if in.Excluded {
		rate = 0
	}
	multi := num.BPS(num.BPSScale)
	if in.TargetOrdinal > 0 {
		multi = p.Heal.LifestealSecondary
	}
	v := num.ProductF(float64(max(in.HPLoss, 0)), num.BPS(rate).Float64(), sc.Lifesteal.Float64(), multi.Float64())
	amount, err := num.FloorFloat(max(v, 0))
	if err != nil {
		return HealResult{}, w, fmt.Errorf("%w: lifesteal: %w", ErrInvalidInput, err)
	}
	wanted := min(amount, max(in.Missing, 0))
	granted, clipped, out, err := SpendRecovery(p, RecoveryInput{
		Scene: in.Scene, TargetInPVPCombat: in.AttackerInPVP,
		MaxHP: get(&in.Attacker, attr.StatHPMax), Amount: wanted, At: in.At,
	}, w)
	if err != nil {
		return HealResult{}, w, err
	}
	return HealResult{
		FormulaVersion:     p.FormulaVersion,
		ConfigHash:         p.ConfigHash,
		CasterPanelVersion: in.Attacker.PanelVersion,
		TargetPanelVersion: in.Attacker.PanelVersion,
		Steps:              []StepValue{{StepHealTheoretical, v}, {StepHealBudget, float64(granted)}},
		Raw:                amount,
		Effective:          granted,
		Overheal:           amount - wanted,
		BudgetClipped:      clipped,
	}, out, nil
}

// ExpireShields removes the shields whose absolute expiry has passed
// (ExpiresAt ≤ at; §6.2 "到时"). A zero ExpiresAt never ends by time. The
// input state is not modified; when nothing expires it is returned as is.
func ExpireShields(target TargetState, at num.Millis) TargetState {
	expired := func(s Shield) bool { return s.ExpiresAt > 0 && Expired(s.ExpiresAt, at) }
	if !slices.ContainsFunc(target.Shields, expired) {
		return target
	}
	kept := make([]Shield, 0, len(target.Shields))
	for _, s := range target.Shields {
		if !expired(s) {
			kept = append(kept, s)
		}
	}
	return TargetState{HP: target.HP, Shields: kept}
}
