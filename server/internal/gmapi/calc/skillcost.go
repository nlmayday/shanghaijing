package calc

import (
	"errors"
	"fmt"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// calcSkillCost lists mana cost (04 §9.2), budget coefficient, cooldown,
// the §10.1 static efficiency and the §4.1 budget check of the requested
// active skills, all through rules/skill.
func calcSkillCost(c *call, req *pb.CalcSkillCostRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Skill); err != nil {
		return nil, unbound(bind.Skill, err)
	}
	p := env.Bundle.Skill.Params
	skills, err := requestedSkills(p, req)
	if err != nil {
		return nil, err
	}
	exceptions := bind.BudgetExceptions(env.Bundle)
	resp := &pb.CalcSkillCostResponse{}
	for _, sk := range skills {
		out, err := skillCost(p, sk, exceptions)
		if err != nil {
			return nil, err
		}
		resp.Skills = append(resp.Skills, out)
	}
	if req.GetIncludeManualOutput() {
		if err := manualOutputs(c, env, req, resp); err != nil {
			return nil, err
		}
	}
	return resp, nil
}

// requestedSkills returns the named skills, or every active skill (no basic
// attacks or soul abilities) unlocked by node when node is set.
func requestedSkills(p skill.Params, req *pb.CalcSkillCostRequest) ([]skill.Contract, error) {
	if ids := req.GetSkillIds(); len(ids) > 0 {
		out := make([]skill.Contract, 0, len(ids))
		for _, id := range ids {
			i := slices.IndexFunc(p.Skills, func(s skill.Contract) bool { return string(s.SkillID) == id })
			if i < 0 {
				return nil, invalid("unknown skill "+id, "skill_ids")
			}
			out = append(out, p.Skills[i])
		}
		return out, nil
	}
	node := build.Node(req.GetNode())
	var out []skill.Contract
	for _, s := range p.Skills {
		if s.Route == skill.RouteBasic || s.Route == skill.RouteSoul || (node > 0 && s.UnlockNode > node) {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

func skillCost(p skill.Params, sk skill.Contract, exceptions []skill.BudgetException) (*pb.SkillCost, error) {
	mp, err := skill.ManaCost(p, sk)
	if err != nil {
		return nil, fromRules(err, "skill_ids")
	}
	st, err := skill.SkillStatic(p, sk)
	if err != nil {
		return nil, fromRules(err, "skill_ids")
	}
	check := skill.BudgetCheck(p, sk, exceptions)
	if check != nil && !errors.Is(check, skill.ErrBudget) {
		return nil, fromRules(check, "skill_ids")
	}
	out := &pb.SkillCost{SkillId: string(sk.SkillID), CooldownMs: int64(sk.Cooldown), BudgetCoefficientFp: int32(sk.BudgetCoefficient),
		MpCost: int32(mp), EfficiencyMicro: toMicro(st.LongTerm), Burst_3SCoefficientMicro: toMicro(st.Peak3s), WithinBudgetRange: check == nil,
		Terms: []*pb.CostTerm{
			{Term: "coefficient", ValueMicro: ratioMicro(sk.Coefficient)},
			{Term: "budget_coefficient", ValueMicro: ratioMicro(sk.BudgetCoefficient)},
			{Term: "max_hp_ratio", ValueMicro: int64(sk.MaxHPRatio) * (microScale / num.BPSScale)},
			{Term: "control_s", ValueMicro: int64(sk.ControlDuration) * (microScale / num.MillisPerSecond)},
			{Term: "displacement_m", ValueMicro: int64(sk.Displacement) * (microScale / num.MillimetresPerMetre)},
		},
		FormulaText: fmt.Sprintf("mp = round_half_up(%g + %g × %g + %g × %g s) = %d", p.Mana.Base.Float64(), p.Mana.PerBudget.Float64(),
			sk.BudgetCoefficient.Float64(), p.Mana.PerCooldownSecond.Float64(), float64(sk.Cooldown)/num.MillisPerSecond, mp)}
	for _, e := range exceptions {
		if e.SkillID == sk.SkillID {
			out.BudgetExceptionIds = append(out.BudgetExceptionIds, string(e.SkillID))
		}
	}
	return out, nil
}

// ratioMicro turns a fixed-point ratio (10000 = 1) into micro units.
func ratioMicro(r num.RatioFP) int64 { return int64(r) * (microScale / num.RatioScale) }

// toMicro rounds a display float to micro units.
func toMicro(v float64) int64 { return int64(num.MulF(v, microScale) + 0.5) }
