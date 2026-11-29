package calc

import (
	"math"
	"net/http"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func waitJobLong(t *testing.T, s *Server, id string) *pb.GetJobResponse {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		var resp pb.GetJobResponse
		mustOK(t)(doCall(t, s, "GetJob", &pb.GetJobRequest{JobId: id}, &resp))
		switch resp.GetJob().GetState() {
		case pb.JobState_JOB_STATE_DONE:
			return &resp
		case pb.JobState_JOB_STATE_FAILED:
			t.Fatalf("job failed: %s", resp.GetJob().GetErrorDetail())
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s stuck in %v", id, resp.GetJob())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// P0-D15 毕业周期: a job; G1 per realm, G2, G3 beside the master table §5
// targets, the enhancement share of 00 §9 item 4 on the simulated P50
// (DEC-2026-099); the same input and seed hit the finished job. Since
// DEC-2026-099 every band is judged on the six conditions: G2 is blocking.
// G1 passes in every realm again since DEC-2026-100 (lianqi and zhuji ask
// only the natal soul).
func TestCalcGraduationCycleFormal(t *testing.T) {
	s := formalServer(t)
	req := &pb.CalcGraduationCycleRequest{Ctx: &pb.CalcContext{Seed: 5}, VirtualCharacters: 200, DailyEffectiveMs: 7_200_000,
		TradeParticipationBps: 4000, PartyMode: pb.PartyMode_PARTY_MODE_FIXED_PARTY}
	var first pb.CalcGraduationCycleResponse
	mustOK(t)(doCall(t, s, "CalcGraduationCycle", req, &first))
	if first.GetJob().GetJobId() == "" || first.GetMeta().GetSeed() != 5 {
		t.Fatalf("first reply %+v", &first)
	}
	done := waitJobLong(t, s, first.GetJob().GetJobId())
	g := done.GetGraduation()
	bands := g.GetBands()
	if len(bands) != 7 || g.GetMeta().GetConfigHash() == "" {
		t.Fatalf("%d bands, meta %v", len(bands), g.GetMeta())
	}
	seen := map[string]bool{}
	for i, b := range bands {
		if b.GetRealmId() == "" || (b.GetBand() == pb.BuildBand_BUILD_BAND_G1 && seen[b.GetRealmId()]) {
			t.Errorf("band row %d realm_id %q missing or repeated", i, b.GetRealmId())
		}
		seen[b.GetRealmId()] = true
	}
	for i, b := range bands[:5] {
		if b.GetBand() != pb.BuildBand_BUILD_BAND_G1 || b.GetVerdict() != pb.Verdict_VERDICT_PASS || b.GetEffectiveMs().GetP50() <= 0 || len(b.GetSlots()) == 0 {
			t.Errorf("G1 row %d: %+v", i, b)
		}
	}
	g2 := bands[5]
	if g2.GetBand() != pb.BuildBand_BUILD_BAND_G2 || g2.GetTargetP50Ms() != 30*3_600_000 || g2.GetTargetP90Ms() != 60*3_600_000 ||
		g2.GetEnhancementShareMinBps() != 1500 || g2.GetEnhancementShareMaxBps() != 3000 ||
		g2.GetVerdict() != pb.Verdict_VERDICT_BLOCKING || len(g2.GetFlows()) == 0 || len(g2.GetSources()) == 0 {
		t.Errorf("G2 %+v", g2)
	}
	// DEC-2026-099: the share is judged on the simulated P50, i.e. the node
	// 12 enhancement hours (275 ÷ 40 = 6.875) over the simulated P50.
	if want := int32(math.Round(6.875 * msPerHour / float64(g2.GetEffectiveMs().GetP50()) * 10_000)); g2.GetEnhancementShareBps() != want {
		t.Errorf("G2 enhancement share %d bps, want simulated %d", g2.GetEnhancementShareBps(), want)
	}
	// DEC-2026-102: the denominator is max(simulated P50, target P50); G1
	// 炼气 finishes faster than its 2 h target, so 0.60 h ÷ 2 h = 3000 bps,
	// inside the 500–3000 red line.
	if lq := bands[0]; lq.GetEnhancementShareBps() != 3000 || lq.GetEnhancementShareBps() > lq.GetEnhancementShareMaxBps() {
		t.Errorf("G1 %s enhancement share %d bps (max %d), want 3000", lq.GetRealmId(), lq.GetEnhancementShareBps(), lq.GetEnhancementShareMaxBps())
	}
	var again pb.CalcGraduationCycleResponse
	mustOK(t)(doCall(t, s, "CalcGraduationCycle", req, &again))
	if again.GetJob().GetJobId() != first.GetJob().GetJobId() || !again.GetJob().GetCacheHit() {
		t.Errorf("same input did not hit: %+v", again.GetJob())
	}
	// A hit on a finished job carries the result in the first reply (C12 #9).
	if again.GetJob().GetState() != pb.JobState_JOB_STATE_DONE || len(again.GetBands()) != 7 || again.GetMeta().GetConfigHash() == "" {
		t.Errorf("cache hit on a finished job: state %v, %d bands, meta %v", again.GetJob().GetState(), len(again.GetBands()), again.GetMeta())
	}
	for _, bad := range []*pb.CalcGraduationCycleRequest{{VirtualCharacters: -1}, {VirtualCharacters: 2_000_000}, {DailyEffectiveMs: 1},
		{TradeParticipationBps: 10001}, {Bands: []pb.BuildBand{pb.BuildBand_BUILD_BAND_G0}}} {
		if code, _ := doCall(t, s, "CalcGraduationCycle", bad, &pb.CalcGraduationCycleResponse{}); code != http.StatusBadRequest {
			t.Errorf("%+v: status %d, want 400", bad, code)
		}
	}
}

// P0-D15 参数覆盖后重算: the equipment draw raised to 3% shortens G1 and
// lists the economy differences (BG-10); overrides are required.
func TestRecomputeWithOverridesFormal(t *testing.T) {
	s := formalServer(t)
	req := &pb.RecomputeWithOverridesRequest{Ctx: &pb.CalcContext{Seed: 2, Overrides: []*pb.ParamOverride{{Key: "param:LOOT-LOOT-PROFILES-V1/normal.equip_bps", Value: "300"}}}}
	var first pb.RecomputeWithOverridesResponse
	mustOK(t)(doCall(t, s, "RecomputeWithOverrides", req, &first))
	done := waitJobLong(t, s, first.GetJob().GetJobId())
	diffs := map[string]*pb.MetricDiff{}
	for _, d := range done.GetRecompute().GetDiffs() {
		diffs[d.GetMetricId()] = d
	}
	z := diffs["G1.zhuji.p50_hours"]
	if z == nil || z.GetReport() != pb.ImpactReport_IMPACT_REPORT_GRADUATION || z.GetOverrideMicro() >= z.GetBaselineMicro() || z.GetDeltaBps() >= 0 {
		t.Errorf("G1 zhuji diff %+v", z)
	}
	if e := diffs["economy.stone_minted"]; e == nil || e.GetReport() != pb.ImpactReport_IMPACT_REPORT_ECONOMY {
		t.Errorf("economy diff %+v", e)
	}
	if code, _ := doCall(t, s, "RecomputeWithOverrides", &pb.RecomputeWithOverridesRequest{}, &pb.RecomputeWithOverridesResponse{}); code != http.StatusBadRequest {
		t.Errorf("no overrides: status %d, want 400", code)
	}
}

var (
	reviewOnce sync.Once
	reviewResp *pb.ListReviewItemsResponse
)

// formalReviewItems is ListReviewItems on the formal configuration, run
// once for the tests that read it: every call runs the same deterministic
// graduation reviews (2000 characters), the slowest step under -race.
func formalReviewItems(t *testing.T) *pb.ListReviewItemsResponse {
	t.Helper()
	s := formalServer(t)
	reviewOnce.Do(func() {
		var resp pb.ListReviewItemsResponse
		if code, body := doCall(t, s, "ListReviewItems", &pb.ListReviewItemsRequest{}, &resp); code == http.StatusOK {
			reviewResp = &resp
		} else {
			t.Errorf("ListReviewItems: status %d: %v", code, body)
		}
	})
	if reviewResp == nil {
		t.Fatal("ListReviewItems failed")
	}
	return reviewResp
}

// P0-D15 待核项: G2 four-piece and G3 six-piece join the list.
func TestListReviewItemsSetItems(t *testing.T) {
	resp := formalReviewItems(t)
	seen := map[string]*pb.ReviewItem{}
	for _, it := range resp.GetItems() {
		seen[it.GetItemId()] = it
	}
	// Current conclusions after DEC-2026-112 (P1-D20): G2 and G3 both met.
	for id, meets := range map[string]bool{"g2-four-set": true, "g3-six-set": true} {
		it := seen[id]
		if it == nil || it.GetReportId() != "shj-sim graduation" || it.GetScope() == "" || len(it.GetInputs()) == 0 || len(it.GetResults()) == 0 || it.GetRecommendation() == "" {
			t.Errorf("%s: %+v", id, it)
			continue
		}
		if it.GetMeetsTarget() != meets {
			t.Errorf("%s meets its target %v, want %v (DEC-2026-112)", id, it.GetMeetsTarget(), meets)
		}
	}
	// soul-fragments lists its input scope (C12 step 19).
	if f := seen["soul-fragments"]; f == nil || len(f.GetInputs()) == 0 {
		t.Errorf("soul-fragments inputs: %+v", f)
	}
}
