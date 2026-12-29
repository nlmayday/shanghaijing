package gmapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// caseWorld is the fake world with a range record: one dummy (entity 1)
// placed, the character (entity 2) 2 m west of it, one settled cast.
type caseWorld struct {
	*fakeWorld
}

func (w caseWorld) ExportRangeRecord(_ context.Context, by port.GMCaller, r *pb.ExportRangeRecordRequest) (*pb.ExportRangeRecordResponse, error) {
	if err := w.record("ExportRangeRecord", by, r); err != nil {
		return nil, err
	}
	dummy, _ := proto.Marshal(&pb.PlaceDummyRequest{Position: &pb.Vec2{XMm: 52000, YMm: 50000}, Defense: 60})
	cast, _ := proto.Marshal(&pb.Envelope{Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{SkillId: "qmj_a1", TargetEntityId: 1}}})
	rec := map[string]any{"version": 1, "config_hash": "abc", "formula_version": "combat.v1", "tick_at": []int64{1000, 1050, 1100, 1150, 1200},
		"inputs": []map[string]any{
			{"tick": 1, "op": "dummy", "msg": dummy},
			{"tick": 1, "op": "join", "character": 7001, "join": map[string]any{
				"loadout": map[string]any{"Class": "qmj", "Manual": "qmj_sha", "Node": 3, "Bar": []string{"qmj_a1"}},
				"state":   map[string]any{"PosXMM": 50000, "PosYMM": 50000}, "gm": true}},
			{"tick": 2, "op": "cmd", "character": 7001, "msg": cast},
		}}
	b, err := json.Marshal(rec)
	return &pb.ExportRangeRecordResponse{Record: b}, err
}

func (w caseWorld) GetSettlementDetails(_ context.Context, by port.GMCaller, r *pb.GetSettlementDetailsRequest) (*pb.GetSettlementDetailsResponse, error) {
	if err := w.record("GetSettlementDetails", by, r); err != nil {
		return nil, err
	}
	return &pb.GetSettlementDetailsResponse{Details: []*pb.SettlementDetail{{SettlementId: 1, Kind: pb.SettlementKind_SETTLEMENT_KIND_DAMAGE,
		Tick: 4, AtUnixMs: 1150, RootEventId: 9, SourceEntityId: 2, TargetEntityId: 1, SkillId: "qmj_a1", HpDamage: 30}}}, nil
}

func caseFixture(t *testing.T) (*fixture, caseWorld) {
	var w caseWorld
	f := newFixture(t, func(c *DebugConfig) {
		w = caseWorld{fakeWorld: c.World.(*fakeWorld)}
		c.World = w
	})
	return f, w
}

// P1-D17: SaveRangeCase reads the caller's range record and details and
// answers with the case file; the session is the caller for both reads.
func TestSaveRangeCaseRoute(t *testing.T) {
	f, w := caseFixture(t)
	rec := f.call("SaveRangeCase", `{"mapInstanceId":"range#7","caseId":"qingming.saved","dpsBandBps":2000}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var res pb.SaveRangeCaseResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.GetFileName() != "qingming.saved.testcase.yaml" || !strings.Contains(res.GetCaseYaml(), "equals_formula: combat.ResolveHit") ||
		!strings.Contains(res.GetCaseYaml(), "metric: dps") || res.GetConfigHash() != "abc" {
		t.Fatalf("reply %v", &res)
	}
	calls := w.snapshot()
	if len(calls) != 2 || calls[0].by != (port.GMCaller{SessionID: testSession, Operator: testOperator}) {
		t.Fatalf("world calls %+v", calls)
	}
	if evs := f.tel.events(); len(evs) != 1 || fieldStr(evs[0], "result") == "REJECTED" {
		t.Errorf("ops events %+v", evs)
	}
}

func TestSaveRangeCaseChecks(t *testing.T) {
	for name, body := range map[string]string{
		"no instance": `{"caseId":"x"}`,
		"bad id":      `{"mapInstanceId":"range#7","caseId":"Bad"}`,
		"wide band":   `{"mapInstanceId":"range#7","caseId":"x","dpsBandBps":10000}`,
	} {
		f, w := caseFixture(t)
		if rec := f.call("SaveRangeCase", body); rec.Code != http.StatusBadRequest || len(w.snapshot()) != 0 {
			t.Errorf("%s: status %d, %d world calls", name, rec.Code, len(w.snapshot()))
		}
	}
	f, w := caseFixture(t)
	w.err = port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "not yours")
	if rec := f.call("SaveRangeCase", `{"mapInstanceId":"range#7","caseId":"x"}`); errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Errorf("another session's range: %d %s", rec.Code, rec.Body.String())
	}
	// A world without range records has no such route.
	if rec := newFixture(t).call("SaveRangeCase", `{"mapInstanceId":"range#7","caseId":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("without records: status %d", rec.Code)
	}
}
