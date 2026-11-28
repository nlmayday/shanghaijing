package calc

import (
	"google.golang.org/protobuf/proto"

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
		"CalcAttributePanel": unary(func() *pb.CalcAttributePanelRequest { return &pb.CalcAttributePanelRequest{} }, calcAttributePanel),
		"CalcSkillCost":      unary(func() *pb.CalcSkillCostRequest { return &pb.CalcSkillCostRequest{} }, calcSkillCost),
		"GenerateEquipment":  unary(func() *pb.GenerateEquipmentRequest { return &pb.GenerateEquipmentRequest{} }, generateEquipment),
		"CalcProductionCost": unary(func() *pb.CalcProductionCostRequest { return &pb.CalcProductionCostRequest{} }, calcProductionCost),
		"CalcSoul":           unary(func() *pb.CalcSoulRequest { return &pb.CalcSoulRequest{} }, calcSoul),
		"SimulateLoot":       unary(func() *pb.SimulateLootRequest { return &pb.SimulateLootRequest{} }, simulateLoot),
		"CalcRewardLedger":   unary(func() *pb.CalcRewardLedgerRequest { return &pb.CalcRewardLedgerRequest{} }, calcRewardLedger),
		"CalcRisk":           unary(func() *pb.CalcRiskRequest { return &pb.CalcRiskRequest{} }, calcRisk),

		// Interfaces that call shj-sim library functions (P0-D12, D13).
		"CalcGrowthTime":  unary(func() *pb.CalcGrowthTimeRequest { return &pb.CalcGrowthTimeRequest{} }, calcGrowthTime),
		"ListReviewItems": unary(func() *pb.ListReviewItemsRequest { return &pb.ListReviewItemsRequest{} }, listReviewItems),

		// Interfaces that call shj-sim, which P0-D11～D14 deliver.
		"CalcMatchDuration":      pending(func() *pb.CalcMatchDurationRequest { return &pb.CalcMatchDurationRequest{} }, "等 P0-D11（shj-sim duel，依赖 P0-A16 矩阵场景库）"),
		"QueryCombatMatrix":      pending(func() *pb.QueryCombatMatrixRequest { return &pb.QueryCombatMatrixRequest{} }, "等 P0-D11（shj-sim matrix，依赖 P0-A16 矩阵场景库）"),
		"CalcGraduationCycle":    pending(func() *pb.CalcGraduationCycleRequest { return &pb.CalcGraduationCycleRequest{} }, "等 P0-D14（shj-sim graduation）"),
		"RecomputeWithOverrides": pending(func() *pb.RecomputeWithOverridesRequest { return &pb.RecomputeWithOverridesRequest{} }, "等 P0-D14（覆盖后的周期与经济差异由 shj-sim graduation、economy 计算）"),
	}
}

// pending decodes the request (so malformed bodies still get
// INVALID_ARGUMENT) and answers NOT_IMPLEMENTED naming the task it waits for.
func pending[Req proto.Message](newReq func() Req, why string) handler {
	return unary(newReq, func(*call, Req) (proto.Message, error) { return nil, notImplemented(why) })
}
