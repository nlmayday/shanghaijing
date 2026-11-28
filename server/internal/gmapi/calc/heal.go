package calc

import (
	"math"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// noMissingCap stands for "attacker missing HP not limiting" in lifesteal.
const noMissingCap = int64(1) << 40

func numRatio(v int64) num.RatioFP { return num.RatioFP(v) }

// playerCombat: in these scenes the caster and target are in player combat
// state, so self heals and shields scale (02_requirements/05 §6.5).
func playerCombat(s combat.SceneType) bool { return s == combat.ScenePVP || s == combat.SceneDuel }

type healCtx struct {
	p     combat.Params
	scene combat.SceneType
	req   *pb.CalcHealShieldRequest
}

func calcHealShield(c *call, req *pb.CalcHealShieldRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Combat); err != nil {
		return nil, unbound(bind.Combat, err)
	}
	scene, err := sceneOf(req.GetSceneType())
	if err != nil {
		return nil, err
	}
	if req.GetAvgAttack() < 0 || req.GetTargetMaxHp() < 0 || outOfRange(req.GetAvgAttack(), req.GetTargetMaxHp(),
		req.GetHeal().GetFlatHeal(), req.GetHeal().GetTargetMissingHp(), req.GetHeal().GetBudgetRemaining(),
		req.GetShield().GetFlatShield(), req.GetShield().GetExistingShieldTotal(), req.GetLifesteal().GetActualHpLoss()) {
		return nil, invalid("avg_attack and target_max_hp must be non-negative", "avg_attack", "target_max_hp")
	}
	h := healCtx{p: env.Bundle.Combat.Params, scene: scene, req: req}
	resp := &pb.CalcHealShieldResponse{}
	if req.GetHeal() != nil {
		if resp.Heal, err = h.heal(); err != nil {
			return nil, err
		}
	}
	if req.GetShield() != nil {
		if resp.Shield, err = h.shield(); err != nil {
			return nil, err
		}
	}
	if req.GetLifesteal() != nil {
		if resp.Lifesteal, err = h.lifesteal(); err != nil {
			return nil, err
		}
	}
	if len(req.GetRecoveryEvents()) > 0 {
		if resp.Recovery, err = h.recovery(); err != nil {
			return nil, err
		}
	}
	return resp, nil
}

// budget is the five-second recovery cap for the target in this scene,
// read through SpendRecovery on an empty window.
func (h healCtx) budget(maxHP int64) (int64, error) {
	g, _, _, err := combat.SpendRecovery(h.p, combat.RecoveryInput{Scene: h.scene, TargetInPVPCombat: playerCombat(h.scene), MaxHP: maxHP, Amount: math.MaxInt64 / 4}, combat.RecoveryWindow{})
	return g, err
}

func (h healCtx) heal() (*pb.HealResult, error) {
	in := h.req.GetHeal()
	if in.GetCoefficientFp() < 0 || in.GetFlatHeal() < 0 || in.GetTargetMissingHp() < 0 || in.GetAoeSourceRank() < 0 {
		return nil, invalid("heal inputs must be non-negative", "heal")
	}
	maxHP := h.req.GetTargetMaxHp()
	w := combat.RecoveryWindow{}
	if in.BudgetRemaining != nil {
		limit, err := h.budget(maxHP)
		if err != nil {
			return nil, fromRules(err)
		}
		if in.GetBudgetRemaining() < 0 || in.GetBudgetRemaining() > limit {
			return nil, invalid("budget_remaining must be within the window cap", "heal.budget_remaining")
		}
		if _, _, w, err = combat.SpendRecovery(h.p, combat.RecoveryInput{Scene: h.scene, TargetInPVPCombat: playerCombat(h.scene), MaxHP: maxHP, Amount: limit - in.GetBudgetRemaining()}, w); err != nil {
			return nil, fromRules(err)
		}
	}
	avg := h.req.GetAvgAttack()
	r, _, err := combat.ResolveHeal(h.p, combat.HealInput{
		Caster: snapOf(1, map[attr.StatID]int64{attr.StatAtkMin: avg, attr.StatAtkMax: avg, attr.StatHealBonus: int64(in.GetHealBonusBps())}),
		Target: snapOf(2, map[attr.StatID]int64{attr.StatHPMax: maxHP, attr.StatHealReceived: int64(in.GetHealReceivedBps()), attr.StatAntiHeal: int64(in.GetAntiHealBps())}),
		Scene:  h.scene, Base: in.GetFlatHeal(), Coefficient: numRatio(int64(in.GetCoefficientFp())), Missing: in.GetTargetMissingHp(),
		SelfCast: h.req.GetSelfCast(), Area: in.GetAoeSourceRank() > 0, SourceSeq: int(in.GetAoeSourceRank()),
		CasterInPVPCombat: playerCombat(h.scene), TargetInPVPCombat: playerCombat(h.scene),
	}, w)
	if err != nil {
		return nil, fromRules(err, "heal")
	}
	out := &pb.HealResult{
		Theoretical:        stepValue(r.Steps, combat.StepHealTheoretical),
		AfterSelfReduction: stepValue(r.Steps, combat.StepHealSelfScale),
		AfterSourceFalloff: stepValue(r.Steps, combat.StepHealFalloff),
		Actual:             r.Effective,
		LimitedBy:          pb.HealLimit_HEAL_LIMIT_NONE,
		Steps:              factorSteps(r.Steps),
	}
	switch {
	case r.BudgetClipped > 0:
		out.LimitedBy = pb.HealLimit_HEAL_LIMIT_RECOVERY_BUDGET
	case r.Overheal > 0:
		out.LimitedBy = pb.HealLimit_HEAL_LIMIT_MISSING_HP
	}
	return out, nil
}

func (h healCtx) shield() (*pb.ShieldResult, error) {
	in := h.req.GetShield()
	if in.GetCoefficientFp() < 0 || in.GetFlatShield() < 0 || in.GetMaxHpRatioBps() < 0 || in.GetExistingShieldTotal() < 0 {
		return nil, invalid("shield inputs must be non-negative", "shield")
	}
	maxHP, avg := h.req.GetTargetMaxHp(), h.req.GetAvgAttack()
	tgt := combat.TargetState{HP: maxHP}
	if in.GetExistingShieldTotal() > 0 {
		tgt.Shields = []combat.Shield{{ID: "existing", Kind: "existing", Remaining: in.GetExistingShieldTotal(), ExpiresAt: 1}}
	}
	r, _, err := combat.ResolveShield(h.p, combat.ShieldInput{
		Caster: snapOf(1, map[attr.StatID]int64{attr.StatAtkMin: avg, attr.StatAtkMax: avg, attr.StatShieldBonus: int64(in.GetShieldBonusBps())}),
		Target: snapOf(2, map[attr.StatID]int64{attr.StatHPMax: maxHP}),
		Scene:  h.scene, Coefficient: numRatio(int64(in.GetCoefficientFp())), Flat: in.GetFlatShield(),
		MaxHPRatio: num.BPS(in.GetMaxHpRatioBps()), Kind: "workbench", ID: "new", ExpiresAt: 2,
		SelfCast: h.req.GetSelfCast(), CasterInPVPCombat: playerCombat(h.scene),
	}, tgt)
	if err != nil {
		return nil, fromRules(err, "shield")
	}
	single, err := h.p.Heal.ShieldSingleCap.Apply(maxHP, num.Floor)
	if err != nil {
		return nil, fromRules(err)
	}
	total, err := h.p.Heal.ShieldTotalCap.Apply(maxHP, num.Floor)
	if err != nil {
		return nil, fromRules(err)
	}
	return &pb.ShieldResult{
		Theoretical:        stepValue(r.Steps, combat.StepHealTheoretical),
		AfterSelfReduction: stepValue(r.Steps, combat.StepHealSelfScale),
		SingleCap:          single,
		TotalCapacityCap:   total,
		Generated:          r.Effective,
		Steps:              factorSteps(r.Steps),
	}, nil
}

func (h healCtx) lifesteal() (*pb.LifestealResult, error) {
	in := h.req.GetLifesteal()
	if in.GetActualHpLoss() < 0 || in.GetLifestealBps() < 0 || in.GetTargetIndex() < 0 {
		return nil, invalid("lifesteal inputs must be non-negative", "lifesteal")
	}
	r, _, err := combat.ResolveLifesteal(h.p, combat.LifestealInput{
		Attacker: snapOf(1, map[attr.StatID]int64{attr.StatHPMax: h.req.GetTargetMaxHp(), attr.StatBasicLifesteal: int64(in.GetLifestealBps())}),
		Scene:    h.scene, HPLoss: in.GetActualHpLoss(), Basic: true, TargetOrdinal: int(in.GetTargetIndex()),
		Missing: noMissingCap, AttackerInPVP: playerCombat(h.scene),
	}, combat.RecoveryWindow{})
	if err != nil {
		return nil, fromRules(err, "lifesteal")
	}
	return &pb.LifestealResult{Theoretical: stepValue(r.Steps, combat.StepHealTheoretical), Actual: r.Effective, Steps: factorSteps(r.Steps)}, nil
}

func (h healCtx) recovery() (*pb.RecoveryBudgetResult, error) {
	maxHP := h.req.GetTargetMaxHp()
	limit, err := h.budget(maxHP)
	if err != nil {
		return nil, fromRules(err)
	}
	out := &pb.RecoveryBudgetResult{WindowMs: int64(h.p.Heal.RecoveryWindow), WindowCap: limit}
	w := combat.RecoveryWindow{}
	prev := int64(math.MinInt64)
	for i, ev := range h.req.GetRecoveryEvents() {
		if ev.GetKind() == pb.RecoveryKind_RECOVERY_KIND_UNSPECIFIED || ev.GetOffsetMs() < 0 || ev.GetOffsetMs() < prev || ev.GetAmountMaxHpBps() < 0 || ev.GetAmount() < 0 || outOfRange(ev.GetAmount(), ev.GetOffsetMs()) {
			return nil, invalid("recovery events need a kind, non-negative amounts and ascending offsets", "recovery_events")
		}
		prev = ev.GetOffsetMs()
		amount := ev.GetAmount()
		if ev.GetAmountMaxHpBps() > 0 {
			if amount, err = num.BPS(ev.GetAmountMaxHpBps()).Apply(maxHP, num.Floor); err != nil {
				return nil, fromRules(err)
			}
		}
		granted, _, nw, err := combat.SpendRecovery(h.p, combat.RecoveryInput{Scene: h.scene, TargetInPVPCombat: playerCombat(h.scene), MaxHP: maxHP, Amount: amount, At: num.Millis(ev.GetOffsetMs())}, w)
		if err != nil {
			return nil, fromRules(err, "recovery_events")
		}
		w = nw
		var used int64
		for _, e := range w.Entries {
			used += e.Amount
		}
		out.Events = append(out.Events, &pb.RecoveryEventResult{
			Index: int32(i), OffsetMs: ev.GetOffsetMs(), Requested: amount, Applied: granted,
			WindowUsedAfter: used, WindowRemainingAfter: max(limit-used, 0),
		})
	}
	return out, nil
}

func stepValue(steps []combat.StepValue, s combat.Step) float64 {
	for _, st := range steps {
		if st.Step == s {
			return st.Value
		}
	}
	return 0
}

func factorSteps(steps []combat.StepValue) []*pb.FactorStep {
	out := make([]*pb.FactorStep, len(steps))
	prev := 0.0
	for i, s := range steps {
		f := 1.0
		if i > 0 && prev != 0 {
			f = s.Value / prev
		}
		out[i] = &pb.FactorStep{Name: string(s.Step), Factor: f, ValueAfter: s.Value}
		prev = s.Value
	}
	return out
}
