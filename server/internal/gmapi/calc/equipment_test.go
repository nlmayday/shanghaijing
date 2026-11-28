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
