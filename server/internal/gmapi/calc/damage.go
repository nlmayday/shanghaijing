package calc

import (
	"math"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

const (
	microPerUnit = 1_000_000
	// maxInput bounds every integer input; larger values are outside what the
	// workbench demonstrates and could overflow the safe float range.
	maxInput = int64(1) << 40
)

func outOfRange(vals ...int64) bool {
	for _, v := range vals {
		if v > maxInput || v < -maxInput {
			return true
		}
	}
	return false
}

// snapOf builds a combat-layer snapshot from stat values.
func snapOf(version uint64, vals map[attr.StatID]int64) attr.Snapshot {
	s := attr.Snapshot{PanelVersion: version, Layer: attr.LayerCombat}
	for k, v := range vals {
		if i, ok := k.Index(); ok {
			s.Values[i] = v
		}
	}
	return s
}

func knownSceneType(s string) bool {
	for _, sc := range scenes {
		if string(sc) == s {
			return true
		}
	}
	return false
}

func sceneOf(s string) (combat.SceneType, error) {
	if s == "" || !knownSceneType(s) {
		return "", invalid("unknown scene_type "+s, "scene_type")
	}
	return combat.SceneType(s), nil
}

// damageInput is a validated CalcDamageRequest in formula-library terms.
type damageInput struct {
	scene            combat.SceneType
	attacker, target attr.Snapshot
	anchors          attr.NodeAnchors
	u                float64
	coef             int64
	flat             int64
	canCrit, block   bool
}

func readDamage(c *call, env *Env, req *pb.CalcDamageRequest) (damageInput, error) {
	var in damageInput
	scene, err := sceneOf(req.GetSceneType())
	if err != nil {
		return in, err
	}
	a, t, sk := req.GetAttacker(), req.GetTarget(), req.GetSkill()
	switch {
	case a == nil:
		return in, invalid("attacker required", "attacker")
	case t == nil:
		return in, invalid("target required", "target")
	case sk == nil:
		return in, invalid("skill required", "skill")
	case a.GetAttackMin() < 0 || a.GetAttackMax() < a.GetAttackMin():
		return in, invalid("attack range must satisfy 0 ≤ min ≤ max", "attacker.attack_min", "attacker.attack_max")
	case a.AttackSampleUMicro != nil && (a.GetAttackSampleUMicro() < 0 || a.GetAttackSampleUMicro() >= microPerUnit):
		return in, invalid("attack sample U must be in [0, 1)", "attacker.attack_sample_u_micro")
	case t.GetDefense() < 0 || a.GetFlatPen() < 0 || t.GetFlatArmorBreak() < 0 || sk.GetFlatDamage() < 0 || sk.GetCoefficientFp() < 0:
		return in, invalid("defense, flat values and coefficient must be non-negative")
	case outOfRange(a.GetAttackMax(), a.GetFlatPen(), t.GetDefense(), t.GetK(), t.GetFlatArmorBreak(), sk.GetFlatDamage()):
		return in, invalid("value outside the workbench range")
	case t.K != nil && t.GetK() <= 0:
		return in, invalid("K must be positive", "target.k")
	}
	critMult := int64(a.GetCritMultBps())
	if critMult == 0 && env.Snapshot != nil {
		if critMult, err = bind.CritBaseMultiplier(env.Snapshot); err != nil {
			return in, unbound(bind.Combat, err)
		}
	}
	anchors, err := targetAnchors(env, t)
	if err != nil {
		return in, err
	}
	in = damageInput{
		scene:   scene,
		anchors: anchors,
		u:       0.5,
		coef:    int64(sk.GetCoefficientFp()),
		flat:    sk.GetFlatDamage(),
		canCrit: !sk.GetCritDisabled(),
		block:   sk.GetBlockable(),
		attacker: snapOf(1, map[attr.StatID]int64{
			attr.StatAtkMin: a.GetAttackMin(), attr.StatAtkMax: a.GetAttackMax(),
			attr.StatCritChance: int64(a.GetCritChanceBps()), attr.StatCritMult: critMult,
			attr.StatDamageBonus: int64(a.GetDamageBonusBps()), attr.StatPercentPen: int64(a.GetPercentPenBps()),
			attr.StatFlatPen: a.GetFlatPen(),
		}),
		target: snapOf(2, map[attr.StatID]int64{
			attr.StatDef: t.GetDefense(), attr.StatCritResist: int64(t.GetCritResistBps()),
			attr.StatCritDamageReduce: int64(t.GetCritDamageReduceBps()), attr.StatVulnerability: int64(t.GetVulnerabilityBps()),
			attr.StatDamageReduction: int64(t.GetDamageReductionBps()), attr.StatPercentArmorBreak: int64(t.GetPercentArmorBreakBps()),
			attr.StatFlatArmorBreak: t.GetFlatArmorBreak(), attr.StatBlockChance: int64(t.GetBlockChanceBps()),
			attr.StatBlockReduction: int64(t.GetBlockReductionBps()),
		}),
	}
	if a.AttackSampleUMicro != nil {
		in.u = float64(a.GetAttackSampleUMicro()) / microPerUnit
	}
	return in, nil
}

// targetAnchors takes K from the request, or the node's standard K
// (02_requirements/05 §4.1, §9) when the realm package is bound.
func targetAnchors(env *Env, t *pb.DamageTarget) (attr.NodeAnchors, error) {
	if t.K != nil {
		return attr.NodeAnchors{Node: build.Node(t.GetNode()), K: t.GetK()}, nil
	}
	if t.GetNode() <= 0 {
		return attr.NodeAnchors{}, invalid("give K or a node", "target.k", "target.node")
	}
	if err := env.Bundle.Err(bind.Realm); err != nil {
		return attr.NodeAnchors{}, unbound(bind.Realm, err)
	}
	an, err := realm.Anchors(env.Bundle.Realm.Params, build.Node(t.GetNode()))
	if err != nil {
		return attr.NodeAnchors{}, invalid(err.Error(), "target.node")
	}
	return an, nil
}

func (in damageInput) hit(p combat.Params, s contract.Streams, eventID uint64) (combat.HitResult, error) {
	return combat.ResolveHit(p, combat.HitInput{
		EventID: eventID, HitSeq: 1,
		Attacker: in.attacker, Target: in.target, TargetAnchors: in.anchors,
		Coefficient: numRatio(in.coef), FlatDamage: in.flat,
		Scene: in.scene, Blockable: in.block, CanCrit: in.canCrit, Steps: combat.StepOrder(),
	}, s)
}

func calcDamage(c *call, req *pb.CalcDamageRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Combat); err != nil {
		return nil, unbound(bind.Combat, err)
	}
	p := env.Bundle.Combat.Params
	in, err := readDamage(c, env, req)
	if err != nil {
		return nil, err
	}
	var branch [2][2]combat.HitResult // [crit][blocked]
	for ci, crit := range []bool{false, true} {
		for bi, blocked := range []bool{false, true} {
			r, err := in.hit(p, branchStreams{u: in.u, crit: crit && in.canCrit, block: blocked}, 1)
			if err != nil {
				return nil, fromRules(err)
			}
			branch[ci][bi] = r
		}
	}
	rec := &recordingStreams{inner: contract.PlatformStreams{}}
	roll, err := in.hit(p, rec, c.seed)
	if err != nil {
		return nil, fromRules(err)
	}
	return damageResponse(p, in, branch, roll, rec.u), nil
}

func damageResponse(p combat.Params, in damageInput, br [2][2]combat.HitResult, roll combat.HitResult, u float64) *pb.CalcDamageResponse {
	d1 := combat.EffectiveDefense(attr.Snapshot{}, in.target)
	d2 := combat.EffectiveDefense(in.attacker, in.target)
	ct := combat.CritTerms(p, in.attacker, in.target)
	uncapped := in.target
	if i, ok := attr.StatCritResist.Index(); ok {
		uncapped.Values[i] = 0
	}
	capped := combat.CritTerms(p, in.attacker, uncapped)
	critChance := ct.Chance
	if !in.canCrit {
		critChance = 0
	}
	blockChance := 0.0
	if in.block {
		blockChance = min(max(float64(in.target.Values[mustIndex(attr.StatBlockChance)])/10000, 0), 1)
	}
	pc := critChance.Float64()
	expected := (1-pc)*(1-blockChance)*last(br[0][0]) + (1-pc)*blockChance*last(br[0][1]) +
		pc*(1-blockChance)*last(br[1][0]) + pc*blockChance*last(br[1][1])
	return &pb.CalcDamageResponse{
		Defense:             &pb.DefenseBreakdown{AfterArmorBreak: d1, EffectiveDefense: d2, DefenseMult: combat.DefenseMultiplier(in.anchors.K, d2), K: in.anchors.K},
		Crit:                &pb.CritBreakdown{SceneCapBps: int32(p.CritCap), CappedChanceBps: int32(capped.Chance), EffectiveChanceBps: int32(critChance), EffectiveMult: ct.Multiplier},
		RawDamage:           rawValue(br[0][0]),
		NormalDamage:        br[0][0].Final,
		CritDamage:          br[1][0].Final,
		NormalBlockedDamage: br[0][1].Final,
		CritBlockedDamage:   br[1][1].Final,
		ExpectedDamage:      expected,
		Steps:               damageSteps(br[0][0], br[1][0]),
		SeededRoll: &pb.DamageRoll{
			AttackSampleUMicro: int64(math.Floor(u * microPerUnit)), AttackSample: roll.AttackSample,
			Crit: roll.Critical, Blocked: roll.Blocked, FinalDamage: roll.Final,
		},
	}
}

func mustIndex(s attr.StatID) attr.StatIndex {
	i, _ := s.Index()
	return i
}

// last is the unfloored value after the last resolved step.
func last(r combat.HitResult) float64 {
	if len(r.Steps) == 0 {
		return 0
	}
	return r.Steps[len(r.Steps)-1].Value
}

// rawValue is the value after the skill coefficient step (raw damage R).
func rawValue(r combat.HitResult) float64 {
	for _, s := range r.Steps {
		if s.Step == combat.StepSkillCoefficient {
			return s.Value
		}
	}
	return float64(r.Raw)
}

// damageSteps pairs the normal and crit branches step by step; factor is the
// ratio to the previous step of the normal branch (1 for checks).
func damageSteps(normal, crit combat.HitResult) []*pb.DamageStep {
	out := make([]*pb.DamageStep, 0, len(normal.Steps))
	prev := 0.0
	for i, s := range normal.Steps {
		f := 1.0
		if i > 0 && prev != 0 {
			f = s.Value / prev
		}
		cv := s.Value
		if i < len(crit.Steps) {
			cv = crit.Steps[i].Value
		}
		out = append(out, &pb.DamageStep{Order: int32(i + 1), Stage: string(s.Step), Factor: f, NormalValue: s.Value, CritValue: cv})
		prev = s.Value
	}
	return out
}
