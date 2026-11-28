package calc

import (
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 07 §15: a node 20 宝品 青冥 weapon from a fixed seed; the same seed gives the
// same item and the budget recheck holds.
func TestGenerateEquipmentDeterministic(t *testing.T) {
	s := formalServer(t)
	req := &pb.GenerateEquipmentRequest{Ctx: &pb.CalcContext{Seed: 42}, Node: 20, SlotId: "weapon", QualityId: "bao", ClassId: "qmj"}
	var a, b pb.GenerateEquipmentResponse
	mustOK(t)(doCall(t, s, "GenerateEquipment", req, &a))
	mustOK(t)(doCall(t, s, "GenerateEquipment", req, &b))
	if !proto.Equal(a.GetItem(), b.GetItem()) {
		t.Fatalf("same seed, different items:\n%v\n%v", a.GetItem(), b.GetItem())
	}
	it := a.GetItem()
	if it.GetNode() != 20 || it.GetSlotId() != "weapon" || it.GetQualityId() != "bao" || len(it.GetBaseStats()) == 0 || it.GetAptitudeMicro() == 0 ||
		len(it.GetAffixes()) == 0 || it.GetAptitudeBandId() == "" {
		t.Fatalf("item %+v", it)
	}
	if !a.GetBudget().GetWithinBudget() || a.GetBudget().GetNaturalBudgetEpuMicro() == 0 || len(a.GetSteps()) == 0 || a.GetRuleVersion() == "" {
		t.Fatalf("budget %+v steps %d rule %q", a.GetBudget(), len(a.GetSteps()), a.GetRuleVersion())
	}
	req.SetId = "set_qm"
	mustOK(t)(doCall(t, s, "GenerateEquipment", req, &a))
	if a.GetItem().GetSetId() != "set_qm" || a.GetBudget().GetReserveEpuMicro() == 0 {
		t.Fatalf("set replacement %+v %+v", a.GetItem(), a.GetBudget())
	}
}

// Playtest step 9: a node 20 灵品 weapon at aptitude 1.00 has base attack 386
// (02_requirements/21 §3); no class given picks any class's template (the
// class weapons share base values).
func TestGenerateEquipmentFixedAptitude(t *testing.T) {
	s := formalServer(t)
	var resp pb.GenerateEquipmentResponse
	req := &pb.GenerateEquipmentRequest{Ctx: &pb.CalcContext{Seed: 1}, Node: 20, SlotId: "weapon", QualityId: "ling", AptitudeMicro: proto.Int64(1_000_000)}
	mustOK(t)(doCall(t, s, "GenerateEquipment", req, &resp))
	if got := statValue(resp.GetItem().GetBaseStats(), "ATK_AVG"); got != 386 || resp.GetItem().GetAptitudeMicro() != 1_000_000 {
		t.Fatalf("base attack %d aptitude %d, want 386 at 1.00", got, resp.GetItem().GetAptitudeMicro())
	}
	req.AptitudeMicro = nil
	mustOK(t)(doCall(t, s, "GenerateEquipment", req, &resp))
}

// 02_requirements/07 §7.2 example 1: 神品 ring, aptitude 0.95, three T5
// affixes (attack, lifesteal, percent pen) trigger the over-budget handling;
// lowering the base share is enough and the affixes stay.
func TestGenerateEquipmentForcedAffixesOverBudget(t *testing.T) {
	s := formalServer(t)
	var resp pb.GenerateEquipmentResponse
	req := &pb.GenerateEquipmentRequest{Ctx: &pb.CalcContext{Seed: 1}, Node: 20, SlotId: "ring", QualityId: "shen", AptitudeMicro: proto.Int64(950_000),
		ForcedAffixes: []*pb.AffixPick{{AffixId: "aff_atk", Tier: 5}, {AffixId: "aff_lifesteal", Tier: 5}, {AffixId: "aff_percent_pen", Tier: 5}}}
	mustOK(t)(doCall(t, s, "GenerateEquipment", req, &resp))
	if !resp.GetOverBudgetHandled() || len(resp.GetAdjustments()) == 0 || !resp.GetBudget().GetWithinBudget() {
		t.Fatalf("over budget handled %v adjustments %v budget %+v", resp.GetOverBudgetHandled(), resp.GetAdjustments(), resp.GetBudget())
	}
	if resp.GetAdjustments()[0].GetAction() != pb.BudgetAdjustmentAction_BUDGET_ADJUSTMENT_ACTION_LOWER_BASE_SHARE || resp.GetItem().GetBaseShareBps() != 6500 {
		t.Fatalf("adjustments %v base share %d", resp.GetAdjustments(), resp.GetItem().GetBaseShareBps())
	}
	if n := len(resp.GetItem().GetAffixes()); n != 3 || resp.GetItem().GetAffixes()[0].GetTier() != 5 {
		t.Fatalf("affixes %v", resp.GetItem().GetAffixes())
	}
	for _, bad := range [][]*pb.AffixPick{{{AffixId: "nope", Tier: 5}}, {{AffixId: "aff_atk", Tier: 99}}} {
		req.ForcedAffixes = bad
		if code, _ := doCall(t, s, "GenerateEquipment", req, &pb.GenerateEquipmentResponse{}); code != 400 {
			t.Errorf("%v: status %d, want 400", bad, code)
		}
	}
}

func TestGenerateEquipmentRejects(t *testing.T) {
	s := formalServer(t)
	for _, req := range []*pb.GenerateEquipmentRequest{
		{Node: 99, SlotId: "weapon", QualityId: "bao", ClassId: "qmj"},
		{Node: 20, SlotId: "weapon", QualityId: "nope", ClassId: "qmj"},
		{Node: 20, SlotId: "nope", QualityId: "bao"},
		{Node: 20, TemplateId: "eq_lq_wpn_qm", QualityId: "bao"},
	} {
		if code, _ := doCall(t, s, "GenerateEquipment", req, &pb.GenerateEquipmentResponse{}); code != 400 {
			t.Errorf("%+v: status %d, want 400", req, code)
		}
	}
}
