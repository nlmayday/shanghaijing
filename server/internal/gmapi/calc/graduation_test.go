package calc

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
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
// (DEC-2026-099, DEC-2026-102); the same input and seed hit the finished
// job. P1-D21: the verdicts and shares are not pinned but computed from the
// current configuration (each row's verdict from its own percentiles and
// targets; the G1 炼气 and G2 rows equal shj-sim run on the same input).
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
		if want := verdictOfRow(b); b.GetVerdict() != want {
			t.Errorf("band row %d %s verdict %v, want %v from its percentiles and targets", i, b.GetRealmId(), b.GetVerdict(), want)
		}
	}
	for i, b := range bands[:5] {
		if b.GetBand() != pb.BuildBand_BUILD_BAND_G1 || b.GetEffectiveMs().GetP50() <= 0 || len(b.GetSlots()) == 0 {
			t.Errorf("G1 row %d: %+v", i, b)
		}
	}
	if g2 := bands[5]; g2.GetBand() != pb.BuildBand_BUILD_BAND_G2 || len(g2.GetFlows()) == 0 || len(g2.GetSources()) == 0 {
		t.Errorf("G2 %+v", g2)
	}
	assertRowsFromConfig(t, req, map[int]*pb.BandCycle{0: bands[0], 5: bands[5]})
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

// verdictOfRow is 00 §5's verdict of a row: P50 over its target blocks, P90
// over is observed, otherwise it passes (a band not reached is over).
func verdictOfRow(b *pb.BandCycle) pb.Verdict {
	over := func(v, target int64) bool { return v == notReachedMs || v > target }
	switch {
	case over(b.GetEffectiveMs().GetP50(), b.GetTargetP50Ms()):
		return pb.Verdict_VERDICT_BLOCKING
	case over(b.GetEffectiveMs().GetP90(), b.GetTargetP90Ms()):
		return pb.Verdict_VERDICT_OUTSIDE_OBSERVE
	}
	return pb.Verdict_VERDICT_PASS
}

// assertRowsFromConfig runs shj-sim graduation on the job's input for the
// given target rows and expects the job's rows to equal them: targets,
// percentiles, enhancement share and red line, verdict, sources and flows
// all follow the current configuration.
func assertRowsFromConfig(t *testing.T, req *pb.CalcGraduationCycleRequest, rows map[int]*pb.BandCycle) {
	t.Helper()
	env, err := formalEnvs.Base()
	if err != nil {
		t.Fatal(err)
	}
	in, err := graduationInput(env, req.GetCtx().GetSeed(), req.GetVirtualCharacters())
	if err != nil {
		t.Fatal(err)
	}
	sc, err := gradScenario(req)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := in.Targets()
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range rows {
		res, err := sim.GraduationCycles(in, sc, targets[i:i+1])
		if err != nil {
			t.Fatal(err)
		}
		want, err := bandCycle(in, res[0])
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(got, want) {
			t.Errorf("row %d (%s %s):\n got %v\nwant %v (shj-sim on the current configuration)", i, targets[i].Band, targets[i].Realm, got, want)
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
	// P1-D21: whether each item meets its target follows from its own base
	// P50 and P90 against the §5 targets it lists, not a pinned conclusion.
	for _, id := range []string{"g2-four-set", "g3-six-set"} {
		it := seen[id]
		if it == nil || it.GetReportId() != "shj-sim graduation" || it.GetScope() == "" || len(it.GetInputs()) == 0 || len(it.GetResults()) == 0 || it.GetRecommendation() == "" {
			t.Errorf("%s: %+v", id, it)
			continue
		}
		in, res := reviewValues(it.GetInputs()), reviewValues(it.GetResults())
		meets := res["p50"] <= in["target_p50"] && res["p90"] <= in["target_p90"]
		if it.GetMeetsTarget() != meets {
			t.Errorf("%s meets its target %v, want %v (P50 %d / P90 %d against %d / %d micro h)", id, it.GetMeetsTarget(), meets, res["p50"], res["p90"], in["target_p50"], in["target_p90"])
		}
	}
	// soul-fragments lists its input scope (C12 step 19).
	if f := seen["soul-fragments"]; f == nil || len(f.GetInputs()) == 0 {
		t.Errorf("soul-fragments inputs: %+v", f)
	}
}

func reviewValues(vs []*pb.ReviewValue) map[string]int64 {
	out := map[string]int64{}
	for _, v := range vs {
		out[v.GetKey()] = v.GetValueMicro()
	}
	return out
}
