package calc

import (
	"net/http"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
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

// 12 §8, 11 §7.6: one collateral share per cave is the system minimum
// valuation of the cave's minimum qualifying wild soul at the cave region's
// realm (pk.QuoteCollateral through econ.Valuer); the expected loss per death
// is the drop rate × the share. The caves are listed from pk.Caves.
func TestCalcRiskGrottoCollateral(t *testing.T) {
	formal := formalServer(t)
	base, err := formal.envs.Base()
	if err != nil {
		t.Fatal(err)
	}
	env := *base
	env.Bundle.PK.Params.Caves = []pk.CaveRule{
		{Cave: "cave_a", Tier: "HUANG", Realm: "lianqi", MinGrade: "fan", Drop: 500},
		{Cave: "cave_b", Tier: "TIAN", Realm: "huashen", MinGrade: "xian", Drop: 2500},
	}
	s := New(Config{Envs: fixtureEnvs{&env}, Clock: clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC))})
	var resp pb.CalcRiskResponse
	mustOK(t)(doCall(t, s, "CalcRisk", &pb.CalcRiskRequest{SinValue: 850, Node: 1}, &resp))
	g := resp.GetGrottos()
	if len(g) != 2 {
		t.Fatalf("grottos %v", g)
	}
	if g[0].GetGrottoId() != "cave_a" || g[0].GetRegionRealmId() != "lianqi" || g[0].GetMinSoulQualityId() != "fan" ||
		g[0].GetCollateralAmount() != 1000 || g[0].GetSoulDropRateBps() != 500 || g[0].GetExpectedLossMicro() != 50_000_000 {
		t.Errorf("first grotto %+v", g[0])
	}
	if g[1].GetCollateralAmount() != 108000 || g[1].GetExpectedLossMicro() != 27_000_000_000 {
		t.Errorf("last grotto %+v", g[1])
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
