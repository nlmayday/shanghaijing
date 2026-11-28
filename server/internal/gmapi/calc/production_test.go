package calc

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// BG-08: node 20 full set +0→+12 costs 1147 materials, stone base 13764,
// stone 55056 (02_requirements/22 §2.1; forge testdata).
func TestCalcProductionCostEnhanceBG08(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcProductionCostResponse
	mustOK(t)(doCall(t, s, "CalcProductionCost", &pb.CalcProductionCostRequest{Op: pb.ProductionOp_PRODUCTION_OP_ENHANCE, Node: 20, FromLevel: 0, ToLevel: 12}, &resp))
	if !resp.GetAllowed() || resp.GetMaterialAmount() != 1147 || resp.GetSpiritStoneBaseAmount() != 13764 || resp.GetSpiritStoneAmount() != 55056 || resp.GetRealmRadicand() != 16 {
		t.Fatalf("BG-08 %+v", &resp)
	}
	if len(resp.GetLines()) != 8*12 || resp.GetMeta().GetConfigHash() == "" {
		t.Fatalf("%d lines, meta %+v", len(resp.GetLines()), resp.GetMeta())
	}
}

// 22 §6 node 20 weapon: craft 26 / 780, reforge 11 / 1100, salvage bao 7.
func TestCalcProductionCostCraftReforgeSalvage(t *testing.T) {
	s := formalServer(t)
	one := func(op pb.ProductionOp, q string) *pb.CalcProductionCostResponse {
		var resp pb.CalcProductionCostResponse
		mustOK(t)(doCall(t, s, "CalcProductionCost", &pb.CalcProductionCostRequest{Op: op, Node: 20, SlotIds: []string{"weapon"}, QualityId: q}, &resp))
		return &resp
	}
	if r := one(pb.ProductionOp_PRODUCTION_OP_CRAFT, "ling"); r.GetMaterialAmount() != 26 || r.GetSpiritStoneBaseAmount() != 780 ||
		r.GetCraft().GetOutputNode() != 20 || len(r.GetCraft().GetOutputQualities()) != 2 {
		t.Errorf("craft %+v", r)
	}
	if r := one(pb.ProductionOp_PRODUCTION_OP_REFORGE, "bao"); r.GetMaterialAmount() != 11 || r.GetSpiritStoneBaseAmount() != 1100 {
		t.Errorf("reforge %+v", r)
	}
	if r := one(pb.ProductionOp_PRODUCTION_OP_SALVAGE, "bao"); r.GetMaterialAmount() != 7 {
		t.Errorf("salvage %+v", r)
	}
}

// Inheriting down a major realm is refused (DEC-2026-020); upward keeps 80%
// across one realm gap.
func TestCalcProductionCostInherit(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcProductionCostResponse
	req := &pb.CalcProductionCostRequest{Op: pb.ProductionOp_PRODUCTION_OP_INHERIT, Inherit: &pb.InheritInput{
		SourceNode: 9, SourceSlotId: "weapon", SourceEnhanceLevel: 6, TargetNode: 5, TargetSlotId: "weapon"}}
	mustOK(t)(doCall(t, s, "CalcProductionCost", req, &resp))
	if resp.GetAllowed() || resp.GetRejectReason() != pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_INHERIT_TARGET_REALM_LOWER {
		t.Fatalf("downward inherit %+v", &resp)
	}
	req.Inherit.SourceNode, req.Inherit.TargetNode = 5, 9
	mustOK(t)(doCall(t, s, "CalcProductionCost", req, &resp))
	in := resp.GetInherit()
	if !resp.GetAllowed() || in.GetRetentionBps() != 8000 || in.GetSourceLevelAfter() != 0 || in.GetTargetLevelAfter() < 1 ||
		in.GetTransferredEquivalentAmount() > in.GetSourceEquivalentAmount() {
		t.Fatalf("upward inherit %+v", &resp)
	}
}

func TestCalcProductionCostRejectsBadInput(t *testing.T) {
	s := formalServer(t)
	for _, req := range []*pb.CalcProductionCostRequest{
		{Op: pb.ProductionOp_PRODUCTION_OP_ENHANCE, Node: 99, ToLevel: 1},
		{Op: pb.ProductionOp_PRODUCTION_OP_ENHANCE, Node: 1, FromLevel: 5, ToLevel: 2},
		{Op: pb.ProductionOp_PRODUCTION_OP_UNSPECIFIED, Node: 1},
		{Op: pb.ProductionOp_PRODUCTION_OP_CRAFT, Node: 1, SlotIds: []string{"nope"}, QualityId: "fan"},
	} {
		if code, _ := doCall(t, s, "CalcProductionCost", req, &pb.CalcProductionCostResponse{}); code != 400 {
			t.Errorf("%+v: status %d, want 400", req, code)
		}
	}
}
