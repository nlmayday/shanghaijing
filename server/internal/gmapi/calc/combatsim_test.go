package calc

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// formalSimServer is formalServer with a small matrix run count.
func formalSimServer(t testing.TB) *Server {
	t.Helper()
	s := formalServer(t)
	s.matrixSeeds = 1
	return s
}

// CalcMatchDuration runs the ordered duel through shj-sim's duel library:
// percentiles, win rates, the DEC-2026-012 bracket, thresholds and verdict;
// the same seed gives the same answer.
func TestCalcMatchDurationFormal(t *testing.T) {
	s := formalSimServer(t)
	req := &pb.CalcMatchDurationRequest{Ctx: &pb.CalcContext{Seed: 5}, Band: pb.BuildBand_BUILD_BAND_G1, BandEnd: pb.AttributeBandEnd_ATTRIBUTE_BAND_END_MIDDLE,
		AttackerManualId: "qmj_sha", DefenderManualId: "zyw_jin", Opening: pb.OpeningDistance_OPENING_DISTANCE_MELEE, Simulations: 20}
	var a, b pb.CalcMatchDurationResponse
	mustOK(t)(doCall(t, s, "CalcMatchDuration", req, &a))
	mustOK(t)(doCall(t, s, "CalcMatchDuration", req, &b))
	if a.GetSimTtkMs().GetP50() <= 0 || a.GetBracket() != pb.DurationBracket_DURATION_BRACKET_LONG || a.GetThresholds().GetBlockMaxMs() != 120000 ||
		a.GetVerdict() == pb.Verdict_VERDICT_UNSPECIFIED || a.GetMeta().GetSeed() != 5 {
		t.Fatalf("match duration %+v", &a)
	}
	// No cell has the complete 04 §3.1 estimator input in configuration
	// (ISS-102: the inputs of the G1 mid 金刚 mirror are not in COMBAT-MATRIX-V1).
	if !a.GetStaticEstimateUnavailable() || a.GetStaticEstimateMs() != 0 {
		t.Errorf("static estimate: unavailable %v, %d ms", a.GetStaticEstimateUnavailable(), a.GetStaticEstimateMs())
	}
	a.Meta, b.Meta = nil, nil
	if !proto.Equal(&a, &b) {
		t.Fatal("same seed, different answer")
	}
	for name, bad := range map[string]*pb.CalcMatchDurationRequest{
		"no simulations": {Band: pb.BuildBand_BUILD_BAND_G1, BandEnd: pb.AttributeBandEnd_ATTRIBUTE_BAND_END_MIDDLE, AttackerManualId: "qmj_sha", DefenderManualId: "zyw_jin"},
		"unknown manual": {Band: pb.BuildBand_BUILD_BAND_G1, BandEnd: pb.AttributeBandEnd_ATTRIBUTE_BAND_END_MIDDLE, AttackerManualId: "nope", DefenderManualId: "zyw_jin", Simulations: 2},
		"no band end":    {Band: pb.BuildBand_BUILD_BAND_G1, AttackerManualId: "qmj_sha", DefenderManualId: "zyw_jin", Simulations: 2},
		"too many":       {Band: pb.BuildBand_BUILD_BAND_G1, BandEnd: pb.AttributeBandEnd_ATTRIBUTE_BAND_END_MIDDLE, AttackerManualId: "qmj_sha", DefenderManualId: "zyw_jin", Simulations: maxMatchSimulations + 1},
	} {
		if code, _ := doCall(t, s, "CalcMatchDuration", bad, &pb.CalcMatchDurationResponse{}); code != 400 {
			t.Errorf("%s: status %d, want 400", name, code)
		}
	}
	ranged := proto.Clone(req).(*pb.CalcMatchDurationRequest)
	ranged.Opening = pb.OpeningDistance_OPENING_DISTANCE_RANGED
	if code, er := doCall(t, s, "CalcMatchDuration", ranged, &pb.CalcMatchDurationResponse{}); code != 501 {
		t.Errorf("ranged opening: status %d %v, want 501 (no source for the distance)", code, er)
	}
}

// QueryCombatMatrix starts a job (the same context finds it again), and once
// done returns the 128 cells with the nine records, filterable by run ID.
func TestQueryCombatMatrixFormal(t *testing.T) {
	s := formalSimServer(t)
	req := &pb.QueryCombatMatrixRequest{Ctx: &pb.CalcContext{Seed: 9}}
	var first pb.QueryCombatMatrixResponse
	mustOK(t)(doCall(t, s, "QueryCombatMatrix", req, &first))
	id := first.GetJob().GetJobId()
	if id == "" {
		t.Fatalf("no job: %+v", &first)
	}
	var again pb.QueryCombatMatrixResponse
	mustOK(t)(doCall(t, s, "QueryCombatMatrix", req, &again))
	if again.GetJob().GetJobId() != id || !again.GetJob().GetCacheHit() {
		t.Fatalf("same context started another job: %+v", again.GetJob())
	}
	var done pb.GetJobResponse
	for range 600 {
		mustOK(t)(doCall(t, s, "GetJob", &pb.GetJobRequest{JobId: id}, &done))
		if st := done.GetJob().GetState(); st == pb.JobState_JOB_STATE_DONE || st == pb.JobState_JOB_STATE_FAILED {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	m := done.GetCombatMatrix()
	if done.GetJob().GetState() != pb.JobState_JOB_STATE_DONE || m.GetTotalCells() != 128 || len(m.GetCells()) != 128 || m.GetRunId() != id {
		t.Fatalf("job %+v, matrix cells %d/%d", done.GetJob(), len(m.GetCells()), m.GetTotalCells())
	}
	// The full report downloads from report_url (GET, protojson attachment).
	if m.GetReportUrl() != routePrefix+"report/"+id+".json" {
		t.Fatalf("report_url %q", m.GetReportUrl())
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, m.GetReportUrl(), nil))
	var report pb.QueryCombatMatrixResponse
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") ||
		protojson.Unmarshal(rec.Body.Bytes(), &report) != nil || len(report.GetCells()) != 128 {
		t.Fatalf("report download: %d %q, %d cells", rec.Code, rec.Header().Get("Content-Disposition"), len(report.GetCells()))
	}
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, routePrefix+"report/job-nope.json", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown report: status %d", rec.Code)
	}
	c := m.GetCells()[0]
	if c.GetMetrics().GetEhp() <= 0 || c.GetMetrics().GetTtkMs().GetP50() <= 0 || len(c.GetMetrics().GetResourceCurve()) == 0 || len(c.GetReplayIds()) == 0 ||
		c.GetSeedsPerInstance() != 1 || c.GetInstances() != 1 || c.GetVerdict() == pb.Verdict_VERDICT_UNSPECIFIED {
		t.Fatalf("cell %+v", c)
	}
	var filtered pb.QueryCombatMatrixResponse
	mustOK(t)(doCall(t, s, "QueryCombatMatrix", &pb.QueryCombatMatrixRequest{RunId: id, ManualIds: []string{"qmj_sha"},
		Modes: []pb.MatrixMode{pb.MatrixMode_MATRIX_MODE_PVP}, TargetModes: []pb.TargetMode{pb.TargetMode_TARGET_MODE_SINGLE}}, &filtered))
	if len(filtered.GetCells()) != 4 || filtered.GetTotalCells() != 128 {
		t.Fatalf("filtered %d cells of %d", len(filtered.GetCells()), filtered.GetTotalCells())
	}
	if code, _ := doCall(t, s, "QueryCombatMatrix", &pb.QueryCombatMatrixRequest{RunId: "job-nope"}, &pb.QueryCombatMatrixResponse{}); code != 400 {
		t.Errorf("unknown run: status %d", code)
	}
}

// CalcSkillCost include_manual_output: the eight manuals' 60 s dummy output,
// the share of the reference and the 04 §9 targets, and mana sustain.
func TestCalcSkillCostManualOutputFormal(t *testing.T) {
	s := formalSimServer(t)
	var resp pb.CalcSkillCostResponse
	mustOK(t)(doCall(t, s, "CalcSkillCost", &pb.CalcSkillCostRequest{Ctx: &pb.CalcContext{Seed: 3}, SkillIds: []string{"qmj_a1"}, IncludeManualOutput: true}, &resp))
	if len(resp.GetSkills()) != 1 || len(resp.GetManualOutputs()) != 8 || len(resp.GetManualSustains()) != 8 {
		t.Fatalf("outputs %d sustains %d", len(resp.GetManualOutputs()), len(resp.GetManualSustains()))
	}
	for _, o := range resp.GetManualOutputs() {
		switch o.GetManualId() {
		case "qmj_sha":
			if o.GetRatioVsReferenceBps() != 10000 {
				t.Errorf("reference ratio %d", o.GetRatioVsReferenceBps())
			}
		case "wly_qi":
			if o.GetTargetMinBps() != 7200 || o.GetTargetMaxBps() != 8000 {
				t.Errorf("契兽 target %d–%d", o.GetTargetMinBps(), o.GetTargetMaxBps())
			}
		}
		if o.GetCoefficientPerSecondMicro() <= 0 || o.GetWithEquipmentMicro() <= 0 {
			t.Errorf("output %+v", o)
		}
	}
	var other pb.CalcSkillCostResponse
	mustOK(t)(doCall(t, s, "CalcSkillCost", &pb.CalcSkillCostRequest{SkillIds: []string{"qmj_a1"}, IncludeManualOutput: true, ReferenceManualId: "wly_qi"}, &other))
	for _, o := range other.GetManualOutputs() {
		if o.GetManualId() == "wly_qi" && o.GetRatioVsReferenceBps() != 10000 {
			t.Errorf("reference override ignored: %+v", o)
		}
	}
	if code, _ := doCall(t, s, "CalcSkillCost", &pb.CalcSkillCostRequest{IncludeManualOutput: true, ReferenceManualId: "nope"}, &pb.CalcSkillCostResponse{}); code != 400 {
		t.Errorf("unknown reference: status %d", code)
	}
}
