package combat

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Errors returned by the combat formulas.
var (
	ErrInvalidParams          = errors.New("combat: invalid params")
	ErrInvalidInput           = errors.New("combat: invalid input")
	ErrFormulaVersionMismatch = errors.New("combat: step order differs from the formula version")
)

// Use tags of the RNG_COMBAT streams a hit draws from (02_requirements/05
// §3.3). Each is drawn exactly once per hit, whatever the outcome
// (architecture rule D5).
const (
	TagAttack = "atk"
	TagCrit   = "crit"
	TagBlock  = "block"
)

// Roll step names recorded in HitResult.Rolls.
const (
	RollAttackSample = "combat.attack_sample"
	RollCrit         = "combat.crit"
	RollBlock        = "combat.block"
)

// SceneModifier is one combat_rules.scene_modifiers row (06_data/04 §5.4;
// 02_requirements/05 §6.4 with the DEC-2026-050 scene mapping).
type SceneModifier struct {
	Scene       SceneType
	Damage      num.RatioFP // damage_coefficient_fp
	Heal        num.RatioFP // heal_coefficient_fp
	Lifesteal   num.RatioFP // lifesteal_efficiency_fp
	SelfEffect  num.RatioFP // block_and_self_shield_efficiency_fp (§6.5)
	RecoveryCap num.BPS     // five-second recovery cap, share of max HP (§6.4)
	// AlwaysSelfScale: formal battlefield scenes halve self heals and
	// shields regardless of the caster's state (§6.5, DEC-2026-073).
	AlwaysSelfScale bool
}

// Crit holds the crit terms of §4.2 for one attacker and target.
type Crit struct {
	Chance     num.BPS // effective crit chance Pcrit
	Multiplier float64 // effective crit multiplier Mcrit (applied on a crit)
	Expected   float64 // 1 + Pcrit × (Mcrit − 1)
}

func knownScene(s SceneType) bool {
	switch s {
	case ScenePVE, ScenePVP, SceneVeinWar, SceneDuel, SceneCave:
		return true
	}
	return false
}

// Validate checks the parameters. A step order different from StepOrder()
// is a formula-version mismatch (§4.4).
func (p Params) Validate() error {
	if p.FormulaVersion == "" {
		return fmt.Errorf("%w: formula version required", ErrInvalidParams)
	}
	if !slices.Equal(p.StepOrder, StepOrder()) {
		return fmt.Errorf("%w: params step order %v", ErrFormulaVersionMismatch, p.StepOrder)
	}
	if !p.CritCap.IsProbability() {
		return fmt.Errorf("%w: crit cap %d", ErrInvalidParams, p.CritCap)
	}
	for i, sc := range p.Scenes {
		switch {
		case !knownScene(sc.Scene):
			return fmt.Errorf("%w: unknown scene %q", ErrInvalidParams, sc.Scene)
		case sc.Damage < 0 || sc.Heal < 0 || sc.Lifesteal < 0 || sc.SelfEffect < 0:
			return fmt.Errorf("%w: scene %s: negative coefficient", ErrInvalidParams, sc.Scene)
		case !sc.RecoveryCap.IsProbability():
			return fmt.Errorf("%w: scene %s: recovery cap %d", ErrInvalidParams, sc.Scene, sc.RecoveryCap)
		}
		for _, o := range p.Scenes[:i] {
			if o.Scene == sc.Scene {
				return fmt.Errorf("%w: scene %s listed twice", ErrInvalidParams, sc.Scene)
			}
		}
	}
	if err := p.Heal.validate(); err != nil {
		return err
	}
	if err := p.Control.validate(); err != nil {
		return err
	}
	return p.Triggers.validate()
}

// stepOrder is the built-in order of §4.4.
var stepOrder = [...]Step{
	StepLegality, StepGeometry, StepAttackSample, StepSkillCoefficient,
	StepCrit, StepDamageBonus, StepVulnerability, StepDefense,
	StepDamageReduction, StepScene, StepBlock, StepTransfer, StepShield,
	StepHP, StepLifeSave, StepDeath, StepDerived,
}

// scene returns the modifier row of a scene.
func (p Params) scene(s SceneType) (SceneModifier, bool) {
	for _, sc := range p.Scenes {
		if sc.Scene == s {
			return sc, true
		}
	}
	return SceneModifier{}, false
}

// get reads a stat without copying the snapshot.
func get(s *attr.Snapshot, stat attr.StatID) int64 {
	i, ok := stat.Index()
	if !ok {
		return 0
	}
	return s.Values[i]
}

// onePlus returns 1 + bps/10000 as a float.
func onePlus(bps int64) float64 { return num.BPS(num.BPSScale + bps).Float64() }

// oneMinus returns 1 − bps/10000 as a float.
func oneMinus(bps int64) float64 { return num.BPS(num.BPSScale - bps).Float64() }

// EffectiveDefense returns D2 of §4.1. Armor break is a debuff carried by
// the target; penetration belongs to the attacker (§10.3):
//
//	D1 = max(0, DEF × (1 − percent armor break) − flat armor break)
//	D2 = max(0, D1 × (1 − percent penetration) − flat penetration)
func EffectiveDefense(attacker, target attr.Snapshot) float64 {
	return effectiveDefense(&attacker, &target)
}

func effectiveDefense(attacker, target *attr.Snapshot) float64 {
	d1 := num.MulF(float64(get(target, attr.StatDef)), oneMinus(get(target, attr.StatPercentArmorBreak)))
	d1 = max(0, d1-float64(get(target, attr.StatFlatArmorBreak)))
	d2 := num.MulF(d1, oneMinus(get(attacker, attr.StatPercentPen)))
	return max(0, d2-float64(get(attacker, attr.StatFlatPen)))
}

// DefenseMultiplier returns Mdef = K / (K + D2), with K from the target's node
// anchor (§4.1).
func DefenseMultiplier(k int64, d2 float64) float64 {
	return float64(k) / (float64(k) + d2)
}

// CritTerms returns the crit terms of §4.2:
//
//	Pcapped = clamp(crit, 0, cap); Pcrit = clamp(Pcapped − resist, 0, cap)
//	Mcrit = 1 + (multiplier − 1) × (1 − crit damage reduction)
func CritTerms(p Params, attacker, target attr.Snapshot) Crit {
	return critTerms(p.CritCap, &attacker, &target)
}

func critTerms(critCap num.BPS, attacker, target *attr.Snapshot) Crit {
	capped := min(max(get(attacker, attr.StatCritChance), 0), int64(critCap))
	chance := min(max(capped-get(target, attr.StatCritResist), 0), int64(critCap))
	over := num.BPS(max(get(attacker, attr.StatCritMult)-num.BPSScale, 0)).Float64()
	mult := 1 + num.MulF(over, oneMinus(get(target, attr.StatCritDamageReduce)))
	return Crit{
		Chance:     num.BPS(chance),
		Multiplier: mult,
		Expected:   num.MulAddF(num.BPS(chance).Float64(), mult-1, 1),
	}
}

// checkHit validates one hit. Params are validated once when bound from
// configuration (Validate); per hit only the cheap invariants are checked.
func (p Params) checkHit(in *HitInput) (SceneModifier, error) {
	if p.FormulaVersion == "" || len(p.StepOrder) != len(stepOrder) {
		return SceneModifier{}, fmt.Errorf("%w: params not validated", ErrInvalidParams)
	}
	if !slices.Equal(p.StepOrder, stepOrder[:]) {
		return SceneModifier{}, fmt.Errorf("%w: params step order %v", ErrFormulaVersionMismatch, p.StepOrder)
	}
	if len(in.Steps) > 0 && !slices.Equal(in.Steps, p.StepOrder) {
		return SceneModifier{}, fmt.Errorf("%w: hit step order %v", ErrFormulaVersionMismatch, in.Steps)
	}
	sc, ok := p.scene(in.Scene)
	if !ok {
		return SceneModifier{}, fmt.Errorf("%w: scene %q has no modifier row", ErrInvalidInput, in.Scene)
	}
	if in.TargetAnchors.K <= 0 {
		return SceneModifier{}, fmt.Errorf("%w: target node K %d", ErrInvalidInput, in.TargetAnchors.K)
	}
	return sc, nil
}

func roll(step string, s rng.Stream, v uint64) contract.RollStep {
	return contract.RollStep{Step: step, Stream: s.Audit(), Value: v}
}

func boolValue(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// ResolveHit runs the fixed order of §4.4 from the attack sample through
// scene and block, keeping float intermediates and flooring once (§3.2,
// §4.3). It draws one value each from the attack, crit and block streams.
func ResolveHit(p Params, in HitInput, s contract.Streams) (HitResult, error) {
	sc, err := p.checkHit(&in)
	if err != nil {
		return HitResult{}, err
	}
	atkStream := s.Combat(in.EventID, in.HitSeq, TagAttack)
	a, err := attr.SampleAttack(attr.Params{}, in.Attacker, atkStream)
	if err != nil {
		return HitResult{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	ct := critTerms(p.CritCap, &in.Attacker, &in.Target)
	if !in.CanCrit {
		ct.Chance = 0
	}
	critStream := s.Combat(in.EventID, in.HitSeq, TagCrit)
	crit := critStream.Chance(uint64(ct.Chance), num.BPSScale)
	blockStream := s.Combat(in.EventID, in.HitSeq, TagBlock)
	blockChance := min(max(get(&in.Target, attr.StatBlockChance), 0), num.BPSScale)
	blocked := blockStream.Chance(uint64(blockChance), num.BPSScale) && in.Blockable

	steps := append(in.StepBuf[:0], StepValue{StepAttackSample, a})
	v := num.MulAddF(a, in.Coefficient.Float64(), float64(in.FlatDamage))
	raw := v
	steps = append(steps, StepValue{StepSkillCoefficient, v})
	if crit {
		v = num.MulF(v, ct.Multiplier)
	}
	steps = append(steps, StepValue{StepCrit, v})
	v = num.MulF(v, onePlus(get(&in.Attacker, attr.StatDamageBonus)))
	steps = append(steps, StepValue{StepDamageBonus, v})
	v = num.MulF(v, onePlus(get(&in.Target, attr.StatVulnerability)))
	steps = append(steps, StepValue{StepVulnerability, v})
	beforeDefense := v
	v = num.MulF(v, DefenseMultiplier(in.TargetAnchors.K, effectiveDefense(&in.Attacker, &in.Target)))
	steps = append(steps, StepValue{StepDefense, v})
	v = num.MulF(v, oneMinus(get(&in.Target, attr.StatDamageReduction)))
	steps = append(steps, StepValue{StepDamageReduction, v})
	v = num.MulF(v, sc.Damage.Float64())
	steps = append(steps, StepValue{StepScene, v})
	if blocked {
		v = num.MulF(v, oneMinus(get(&in.Target, attr.StatBlockReduction)))
	}
	steps = append(steps, StepValue{StepBlock, v})

	final, err := num.FloorFloat(max(v, 0))
	if err != nil {
		return HitResult{}, fmt.Errorf("%w: final damage: %w", ErrInvalidInput, err)
	}
	rawInt, _ := num.FloorFloat(max(raw, 0))
	pre, _ := num.FloorFloat(max(beforeDefense, 0))
	rolls := append(in.RollBuf[:0],
		roll(RollAttackSample, atkStream, math.Float64bits(a)),
		roll(RollCrit, critStream, boolValue(crit)),
		roll(RollBlock, blockStream, boolValue(blocked)),
	)
	return HitResult{
		FormulaVersion:       p.FormulaVersion,
		ConfigHash:           p.ConfigHash,
		AttackerPanelVersion: in.Attacker.PanelVersion,
		TargetPanelVersion:   in.Target.PanelVersion,
		AttackSample:         a,
		Raw:                  rawInt,
		Mitigated:            max(pre-final, 0),
		Critical:             crit,
		Blocked:              blocked,
		Final:                final,
		Steps:                steps,
		Rolls:                rolls,
	}, nil
}

// ExpectedHit is the expected (unfloored) damage of one hit with crit taken
// as its expectation and no block (02_requirements/04 §3, §3.1: damage per
// 1.0 coefficient = attack × K/(K + D2) × crit expectation × scene):
//
//	(average attack × coefficient + flat) × E[crit] × (1 + damage bonus)
//	× (1 + vulnerability) × Mdef × (1 − reduction) × scene
func ExpectedHit(p Params, attacker, target attr.Snapshot, anchors attr.NodeAnchors, scene SceneType, coef num.RatioFP, flat int64) (float64, error) {
	sc, ok := p.scene(scene)
	if !ok {
		return 0, fmt.Errorf("%w: scene %q has no modifier row", ErrInvalidInput, scene)
	}
	if anchors.K <= 0 {
		return 0, fmt.Errorf("%w: target node K %d", ErrInvalidInput, anchors.K)
	}
	avg := float64(get(&attacker, attr.StatAtkMin)+get(&attacker, attr.StatAtkMax)) / 2
	v := num.MulAddF(avg, coef.Float64(), float64(flat))
	return num.ProductF(v,
		critTerms(p.CritCap, &attacker, &target).Expected,
		onePlus(get(&attacker, attr.StatDamageBonus)),
		onePlus(get(&target, attr.StatVulnerability)),
		DefenseMultiplier(anchors.K, effectiveDefense(&attacker, &target)),
		oneMinus(get(&target, attr.StatDamageReduction)),
		sc.Damage.Float64()), nil
}
