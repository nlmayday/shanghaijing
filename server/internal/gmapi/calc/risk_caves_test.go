package calc

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Trial-play step 14: the formal configuration lists eight caves, the first
// at 1000 spirit stones and the last two at 108000 (12 §8).
func TestCalcRiskEightCavesFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcRiskResponse
	mustOK(t)(doCall(t, s, "CalcRisk", &pb.CalcRiskRequest{SinValue: 850, Node: 1}, &resp))
	want := []int64{1000, 1415, 4243, 6000, 18000, 25456, 108000, 108000}
	g := resp.GetGrottos()
	if len(g) != len(want) {
		t.Fatalf("grottos %v, want %d", g, len(want))
	}
	for i, w := range want {
		if g[i].GetCollateralAmount() != w {
			t.Errorf("cave %d (%s): collateral %d, want %d", i, g[i].GetGrottoId(), g[i].GetCollateralAmount(), w)
		}
	}
}
