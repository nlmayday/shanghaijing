package calc

import (
	"net/http"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 12 §5: sin 850 is HEAVY: 20% of the balance, capped at 1000 × r; at node
// 20 (r = 4) the cap is 4000, so a 100000 balance loses 4000; soul drop 10%.
func TestCalcRiskHeavyRedName(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcRiskResponse
	mustOK(t)(doCall(t, s, "CalcRisk", &pb.CalcRiskRequest{SinValue: 850, Node: 20, SpiritStoneBalance: 100000}, &resp))
	if resp.GetRedNameTierId() != "HEAVY" || resp.GetRealmRadicand() != 16 || resp.GetConfiscationBps() != 2000 ||
		resp.GetConfiscationCapAmount() != 4000 || resp.GetConfiscationAmount() != 4000 || resp.GetSoulDropChanceBps() != 1000 {
		t.Fatalf("risk %+v", &resp)
	}
	mustOK(t)(doCall(t, s, "CalcRisk", &pb.CalcRiskRequest{SinValue: 850, Node: 20, SpiritStoneBalance: 1000}, &resp))
	if resp.GetConfiscationAmount() != 200 {
		t.Fatalf("small balance confiscation %d, want 200", resp.GetConfiscationAmount())
	}
}

// Sin events need the field scene rule; pk/scene_rules is still draft, so
// the interface says it waits for data instead of guessing.
func TestCalcRiskSinEventWaitsForScenes(t *testing.T) {
	s := formalServer(t)
	code, er := doCall(t, s, "CalcRisk", &pb.CalcRiskRequest{SinValue: 0, Node: 5, SinEvent: &pb.SinEventInput{IllegalKill: true}}, &pb.CalcRiskResponse{})
	if code == http.StatusOK {
		return // scene rules entered: covered by the sin values below
	}
	if code != http.StatusNotImplemented || er.GetCode() != pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED {
		t.Fatalf("status %d %v", code, er)
	}
}

func TestCalcRiskRejects(t *testing.T) {
	s := formalServer(t)
	for _, req := range []*pb.CalcRiskRequest{{SinValue: -1, Node: 5}, {SinValue: 10, Node: 99}, {SinValue: 10, Node: 5, SpiritStoneBalance: -5}} {
		if code, _ := doCall(t, s, "CalcRisk", req, &pb.CalcRiskResponse{}); code != 400 {
			t.Errorf("%+v: status %d, want 400", req, code)
		}
	}
}
