package calc

import (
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
		"SimulateLoot":       unary(func() *pb.SimulateLootRequest { return &pb.SimulateLootRequest{} }, s.simulateLoot),
		"CalcRewardLedger":   unary(func() *pb.CalcRewardLedgerRequest { return &pb.CalcRewardLedgerRequest{} }, calcRewardLedger),
		"CalcRisk":           unary(func() *pb.CalcRiskRequest { return &pb.CalcRiskRequest{} }, calcRisk),

		// Interfaces that call shj-sim library functions (P0-D12, D13).
		"CalcGrowthTime":  unary(func() *pb.CalcGrowthTimeRequest { return &pb.CalcGrowthTimeRequest{} }, calcGrowthTime),
		"ListReviewItems": unary(func() *pb.ListReviewItemsRequest { return &pb.ListReviewItemsRequest{} }, listReviewItems),

		// Jobs that call shj-sim graduation and economy (P0-D14).
		"CalcGraduationCycle":    unary(func() *pb.CalcGraduationCycleRequest { return &pb.CalcGraduationCycleRequest{} }, s.calcGraduationCycle),
		"RecomputeWithOverrides": unary(func() *pb.RecomputeWithOverridesRequest { return &pb.RecomputeWithOverridesRequest{} }, s.recomputeWithOverrides),

		// Interfaces that call shj-sim combat commands (P0-D11).
		"CalcMatchDuration": unary(func() *pb.CalcMatchDurationRequest { return &pb.CalcMatchDurationRequest{} }, calcMatchDuration),
		"QueryCombatMatrix": unary(func() *pb.QueryCombatMatrixRequest { return &pb.QueryCombatMatrixRequest{} }, s.queryCombatMatrix),
	}
}
