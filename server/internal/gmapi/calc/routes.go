package calc

import (
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func (s *Server) routes() map[string]handler {
	return map[string]handler{
		"GetConfigStatus":     unary(func() *pb.GetConfigStatusRequest { return &pb.GetConfigStatusRequest{} }, s.getConfigStatus),
		"GetCatalog":          unary(func() *pb.GetCatalogRequest { return &pb.GetCatalogRequest{} }, s.getCatalog),
		"CalcDamage":          unary(func() *pb.CalcDamageRequest { return &pb.CalcDamageRequest{} }, calcDamage),
		"CalcHealShield":      unary(func() *pb.CalcHealShieldRequest { return &pb.CalcHealShieldRequest{} }, calcHealShield),
		"CalcControlDuration": unary(func() *pb.CalcControlDurationRequest { return &pb.CalcControlDurationRequest{} }, calcControl),
		"GetJob":              unary(func() *pb.GetJobRequest { return &pb.GetJobRequest{} }, s.getJob),

		// Formula-library interfaces whose packages bind from config data.
		"CalcAttributePanel": waitBound(func() *pb.CalcAttributePanelRequest { return &pb.CalcAttributePanelRequest{} }, bind.Realm, bind.Attr),
		"CalcSkillCost":      waitBound(func() *pb.CalcSkillCostRequest { return &pb.CalcSkillCostRequest{} }, bind.Skill),
		"GenerateEquipment":  waitBound(func() *pb.GenerateEquipmentRequest { return &pb.GenerateEquipmentRequest{} }, bind.Item),
		"CalcProductionCost": waitBound(func() *pb.CalcProductionCostRequest { return &pb.CalcProductionCostRequest{} }, bind.Forge),
		"CalcSoul":           waitBound(func() *pb.CalcSoulRequest { return &pb.CalcSoulRequest{} }, bind.Soul),
		"SimulateLoot":       waitBound(func() *pb.SimulateLootRequest { return &pb.SimulateLootRequest{} }, bind.Loot),
		"CalcRewardLedger":   waitBound(func() *pb.CalcRewardLedgerRequest { return &pb.CalcRewardLedgerRequest{} }, bind.Econ),
		"CalcRisk":           waitBound(func() *pb.CalcRiskRequest { return &pb.CalcRiskRequest{} }, bind.PK),

		// Interfaces that call shj-sim, which P0-D11～D14 deliver.
		"CalcMatchDuration":      pending(func() *pb.CalcMatchDurationRequest { return &pb.CalcMatchDurationRequest{} }, "等 P0-D11（shj-sim duel，依赖 P0-A16 矩阵场景库）"),
		"QueryCombatMatrix":      pending(func() *pb.QueryCombatMatrixRequest { return &pb.QueryCombatMatrixRequest{} }, "等 P0-D11（shj-sim matrix，依赖 P0-A16 矩阵场景库）"),
		"CalcGrowthTime":         pending(func() *pb.CalcGrowthTimeRequest { return &pb.CalcGrowthTimeRequest{} }, "等 P0-D12（shj-sim growth）"),
		"CalcGraduationCycle":    pending(func() *pb.CalcGraduationCycleRequest { return &pb.CalcGraduationCycleRequest{} }, "等 P0-D14（shj-sim graduation）"),
		"RecomputeWithOverrides": pending(func() *pb.RecomputeWithOverridesRequest { return &pb.RecomputeWithOverridesRequest{} }, "等 P0-D14（覆盖后的周期与经济差异由 shj-sim graduation、economy 计算）"),
		"ListReviewItems":        pending(func() *pb.ListReviewItemsRequest { return &pb.ListReviewItemsRequest{} }, "等 P0-D12、P0-D13、P0-D14（四条待核项的仿真结论）"),
	}
}

// pending decodes the request (so malformed bodies still get
// INVALID_ARGUMENT) and answers NOT_IMPLEMENTED naming the task it waits for.
func pending[Req proto.Message](newReq func() Req, why string) handler {
	return unary(newReq, func(*call, Req) (proto.Message, error) { return nil, notImplemented(why) })
}

// waitBound answers NOT_IMPLEMENTED naming the missing table while a needed
// package is unbound, and P0-D15 otherwise (the interface is not wired yet).
func waitBound[Req proto.Message](newReq func() Req, pkgs ...bind.Package) handler {
	return unary(newReq, func(c *call, _ Req) (proto.Message, error) {
		env, err := c.ready()
		if err != nil {
			return nil, err
		}
		for _, p := range pkgs {
			if err := env.Bundle.Err(p); err != nil {
				return nil, unbound(p, err)
			}
		}
		return nil, notImplemented("等 P0-D15 后续合入：该接口尚未接到公式库")
	})
}
