package calc

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 08 §5, §6, §8: bao G = 1.13, passive budget 17 × A; SOUL_ATK at node 20
// (A = 1615) gives floor(1615 × 0.0008 × 17) = 21.
func TestCalcSoulValues(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcSoulResponse
	mustOK(t)(doCall(t, s, "CalcSoul", &pb.CalcSoulRequest{SpeciesId: "qiongqi", QualityId: "bao", AptitudeMicro: 1_000_000,
		PassiveId: "SOUL_ATK", WearerNode: 20}, &resp))
	if resp.GetQualityMultFp() != 11300 || resp.GetPassiveBudgetMicro() != 17_000_000 {
		t.Fatalf("G %d budget %d", resp.GetQualityMultFp(), resp.GetPassiveBudgetMicro())
	}
	if p := resp.GetPassive(); p.GetStatId() != "ATK_AVG" || p.GetResolvedValue() != 21 {
		t.Fatalf("passive %+v", p)
	}
}

// 08 §12: three wild fan qiongqi fuse into a bound ling for 5 essence and
// ceil(100 × r) stone; a guild parent is refused.
func TestCalcSoulSynthesis(t *testing.T) {
	s := formalServer(t)
	parent := func(src string) *pb.SoulParent {
		return &pb.SoulParent{SpeciesId: "qiongqi", QualityId: "fan", AptitudeMicro: 1_000_000, SoulRealmId: "lianqi", SourceType: src}
	}
	req := &pb.CalcSoulRequest{SpeciesId: "qiongqi", QualityId: "fan", AptitudeMicro: 1_000_000, WearerNode: 1,
		Synthesis: &pb.SoulSynthesisInput{Parents: []*pb.SoulParent{parent("WILD"), parent("WILD"), parent("FUSED")}}}
	var resp pb.CalcSoulResponse
	mustOK(t)(doCall(t, s, "CalcSoul", req, &resp))
	sy := resp.GetSynthesis()
	if !sy.GetAllowed() || sy.GetOutputQualityId() != "ling" || sy.GetSpiritEssenceAmount() != 5 || sy.GetSpiritStoneAmount() != 100 ||
		!sy.GetBound() || sy.GetOutputSoulRealmId() != "lianqi" || sy.GetSeededRoll().GetAptitudeMicro() == 0 {
		t.Fatalf("synthesis %+v", sy)
	}
	req.Synthesis.Parents[2] = parent("GUILD")
	mustOK(t)(doCall(t, s, "CalcSoul", req, &resp))
	if resp.GetSynthesis().GetAllowed() || resp.GetSynthesis().GetRejectReason() == pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_UNSPECIFIED {
		t.Fatalf("guild parent accepted: %+v", resp.GetSynthesis())
	}
}

func TestCalcSoulRejects(t *testing.T) {
	s := formalServer(t)
	for _, req := range []*pb.CalcSoulRequest{
		{SpeciesId: "nope", QualityId: "fan", AptitudeMicro: 1_000_000},
		{SpeciesId: "qiongqi", QualityId: "fan", AptitudeMicro: 5_000_000},
		{SpeciesId: "qiongqi", QualityId: "fan", AptitudeMicro: 1_000_000, PassiveId: "SOUL_ATK", WearerNode: 99},
	} {
		if code, _ := doCall(t, s, "CalcSoul", req, &pb.CalcSoulResponse{}); code != 400 {
			t.Errorf("%+v: status %d, want 400", req, code)
		}
	}
}
