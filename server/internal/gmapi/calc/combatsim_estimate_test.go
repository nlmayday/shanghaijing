package calc

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 04 §3.1 / trial-play step 15: G1 mid 金刚 mirror shows the static
// estimate 50.2 s alongside the simulation; a cell without inputs says so.
func TestCalcMatchDurationStaticEstimate(t *testing.T) {
	s := formalSimServer(t)
	req := &pb.CalcMatchDurationRequest{Ctx: &pb.CalcContext{Seed: 5}, Band: pb.BuildBand_BUILD_BAND_G1, BandEnd: pb.AttributeBandEnd_ATTRIBUTE_BAND_END_MIDDLE,
		AttackerManualId: "zyw_jin", DefenderManualId: "zyw_jin", Opening: pb.OpeningDistance_OPENING_DISTANCE_MELEE, Simulations: 4}
	var r pb.CalcMatchDurationResponse
	mustOK(t)(doCall(t, s, "CalcMatchDuration", req, &r))
	if r.GetStaticEstimateUnavailable() || r.GetStaticEstimateMs() < 50150 || r.GetStaticEstimateMs() > 50250 || len(r.GetStaticTerms()) == 0 {
		t.Fatalf("static estimate: unavailable %v, %d ms, %d terms", r.GetStaticEstimateUnavailable(), r.GetStaticEstimateMs(), len(r.GetStaticTerms()))
	}
	req.BandEnd = pb.AttributeBandEnd_ATTRIBUTE_BAND_END_DEFENSE
	var other pb.CalcMatchDurationResponse
	mustOK(t)(doCall(t, s, "CalcMatchDuration", req, &other))
	if !other.GetStaticEstimateUnavailable() || other.GetStaticEstimateMs() != 0 {
		t.Errorf("a cell without inputs must say no static estimate: %v, %d", other.GetStaticEstimateUnavailable(), other.GetStaticEstimateMs())
	}
}
