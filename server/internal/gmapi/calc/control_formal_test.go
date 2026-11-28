package calc

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 试玩清单第 6 步 on the formal configuration, where attr is bound: tenacity
// goes through the attr caps (which need node anchors) and the HARD sequence
// gives 0.96 / 0.48 / 0.24 s, then immunity.
func TestCalcControlDurationFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcControlDurationResponse
	mustOK(t)(doCall(t, s, "CalcControlDuration", &pb.CalcControlDurationRequest{DrGroup: "HARD", BaseDurationMs: 1200, TenacityBps: 2000,
		ApplyOffsetsMs: []int64{0, 100, 200, 300}}, &resp))
	apps := resp.GetApplications()
	if resp.GetEffectiveTenacityBps() != 2000 || len(apps) != 4 || apps[0].GetDurationMs() != 960 || apps[1].GetDurationMs() != 480 ||
		apps[2].GetDurationMs() != 240 || !apps[3].GetImmune() {
		t.Fatalf("control %+v", &resp)
	}
}
