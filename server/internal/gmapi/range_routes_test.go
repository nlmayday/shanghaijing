package gmapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// rangeWorld is the fake world with the P1-A20 range observation and
// control calls (caseWorld already has ExportRangeRecord and
// GetSettlementDetails).
type rangeWorld struct {
	caseWorld
}

func (w rangeWorld) GetAttributeSources(_ context.Context, by port.GMCaller, r *pb.GetAttributeSourcesRequest) (*pb.GetAttributeSourcesResponse, error) {
	if err := w.record("GetAttributeSources", by, r); err != nil {
		return nil, err
	}
	return &pb.GetAttributeSourcesResponse{PanelVersion: 4, FormulaVersion: "combat.v1"}, nil
}

func (w rangeWorld) SubscribeCombatEvents(_ context.Context, by port.GMCaller, r *pb.SubscribeCombatEventsRequest, sink func(*pb.SubscribeCombatEventsResponse) error) error {
	if err := w.record("SubscribeCombatEvents", by, r); err != nil {
		return err
	}
	return sink(&pb.SubscribeCombatEventsResponse{Events: []*pb.CombatEventEntry{{Seq: 1, Name: "damage"}, {Seq: 2, Name: "status_added"}}})
}

func (w rangeWorld) SetRangeTime(_ context.Context, by port.GMCaller, r *pb.SetRangeTimeRequest) (*pb.SetRangeTimeResponse, error) {
	if err := w.record("SetRangeTime", by, r); err != nil {
		return nil, err
	}
	return &pb.SetRangeTimeResponse{Paused: r.GetPaused(), SpeedBps: 10000, RangeNowUnixMs: 1234}, nil
}

func (w rangeWorld) SetRangeRandom(_ context.Context, by port.GMCaller, r *pb.SetRangeRandomRequest) (*pb.SetRangeRandomResponse, error) {
	if err := w.record("SetRangeRandom", by, r); err != nil {
		return nil, err
	}
	return &pb.SetRangeRandomResponse{FixedSeed: r.GetFixedSeed(), CritControl: r.GetCritControl()}, nil
}

func (w rangeWorld) ReplayRangeRecord(_ context.Context, by port.GMCaller, r *pb.ReplayRangeRecordRequest) (*pb.ReplayRangeRecordResponse, error) {
	if err := w.record("ReplayRangeRecord", by, r); err != nil {
		return nil, err
	}
	return &pb.ReplayRangeRecordResponse{Details: []*pb.SettlementDetail{{SettlementId: 1, HpDamage: 30}}, ConfigMismatch: true}, nil
}

var _ RangeObserver = rangeWorld{}

func rangeFixture(t *testing.T, mut ...func(*DebugConfig)) (*fixture, rangeWorld) {
	t.Helper()
	var w rangeWorld
	f := newFixture(t, append([]func(*DebugConfig){func(c *DebugConfig) {
		w = rangeWorld{caseWorld{fakeWorld: c.World.(*fakeWorld)}}
		c.World = w
	}}, mut...)...)
	return f, w
}

// rangeRoutes are the seven P1-A20 routes with a valid body each and a
// text the reply must contain.
var rangeRoutes = []struct{ method, body, want string }{
	{"GetSettlementDetails", `{"mapInstanceId":"range#7","afterSettlementId":"0"}`, `"skillId":"qmj_a1"`},
	{"GetAttributeSources", `{"target":{"characterId":"7001"}}`, `"panelVersion":"4"`},
	{"SubscribeCombatEvents", `{"mapInstanceId":"range#7"}`, `"name":"status_added"`},
	{"SetRangeTime", `{"mapInstanceId":"range#7","paused":true}`, `"rangeNowUnixMs":"1234"`},
	{"SetRangeRandom", `{"mapInstanceId":"range#7","fixedSeed":"42","critControl":"RANGE_CRIT_CONTROL_FORCE_CRIT"}`, `"fixedSeed":"42"`},
	{"ExportRangeRecord", `{"mapInstanceId":"range#7"}`, `"record":`},
	{"ReplayRangeRecord", `{"record":"e30="}`, `"configMismatch":true`},
}

// P1-D16: each range route reaches the world with the caller's session and
// writes one successful ops.action.executed.
func TestRangeRoutesSucceed(t *testing.T) {
	for _, r := range rangeRoutes {
		t.Run(r.method, func(t *testing.T) {
			f, w := rangeFixture(t)
			rec := f.call(r.method, r.body)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), r.want) {
				t.Fatalf("status %d body %s, want %s", rec.Code, rec.Body.String(), r.want)
			}
			calls := w.snapshot()
			if len(calls) != 1 || calls[0].method != r.method || calls[0].by != (port.GMCaller{SessionID: testSession, Operator: testOperator}) {
				t.Fatalf("world calls %+v", calls)
			}
			evs := f.tel.events()
			if len(evs) != 1 || fieldStr(evs[0], "operation") != r.method || fieldStr(evs[0], "result") != "SUCCESS" {
				t.Fatalf("ops events %+v", evs)
			}
		})
	}
}

// P1-D16 (TR-31): without the GM key nothing reaches the world; another
// session's range is refused by the world and audited as REJECTED.
func TestRangeRoutesPermission(t *testing.T) {
	for _, r := range rangeRoutes {
		t.Run(r.method, func(t *testing.T) {
			f, w := rangeFixture(t)
			hdr := authed()
			delete(hdr, HeaderGMKey)
			if rec := f.do(r.method, r.body, hdr); rec.Code != http.StatusUnauthorized || len(w.snapshot()) != 0 {
				t.Fatalf("without key: status %d, %d world calls", rec.Code, len(w.snapshot()))
			}
			w.err = port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "not your range")
			rec := f.call(r.method, r.body)
			if rec.Code != http.StatusForbidden || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
				t.Fatalf("another session: status %d %s", rec.Code, rec.Body.String())
			}
			evs := f.tel.events()
			if len(evs) != 1 || fieldStr(evs[0], "result") != "REJECTED" || fieldStr(evs[0], "reason_code") != "ERROR_CODE_PERMISSION_DENIED" {
				t.Fatalf("ops events %+v", evs)
			}
		})
	}
}

func TestRangeRoutesChecks(t *testing.T) {
	for name, c := range map[string][2]string{
		"details without instance": {"GetSettlementDetails", `{}`},
		"sources without target":   {"GetAttributeSources", `{}`},
		"events without instance":  {"SubscribeCombatEvents", `{}`},
		"time without instance":    {"SetRangeTime", `{"paused":true}`},
		"random without instance":  {"SetRangeRandom", `{"fixedSeed":"1"}`},
		"export without instance":  {"ExportRangeRecord", `{}`},
		"replay without record":    {"ReplayRangeRecord", `{}`},
	} {
		f, w := rangeFixture(t)
		if rec := f.call(c[0], c[1]); rec.Code != http.StatusBadRequest || len(w.snapshot()) != 0 {
			t.Errorf("%s: status %d, %d world calls", name, rec.Code, len(w.snapshot()))
		}
	}
	// A world without range observation has none of the routes.
	if rec := newFixture(t).call("SetRangeTime", `{"mapInstanceId":"range#7","paused":true}`); rec.Code != http.StatusNotFound {
		t.Errorf("without range observation: status %d", rec.Code)
	}
}

// A replay record may be larger than the other bodies (64 KiB): the replay
// route takes up to maxReplayBody.
func TestReplayRangeRecordTakesLargeRecord(t *testing.T) {
	f, w := rangeFixture(t)
	big := strings.Repeat("A", maxDebugBody*2)
	if rec := f.call("ReplayRangeRecord", `{"record":"`+big+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("large record: status %d %s", rec.Code, rec.Body.String())
	}
	if len(w.snapshot()) != 1 {
		t.Fatalf("world calls %d", len(w.snapshot()))
	}
	if rec := f.call("SetRangeTime", `{"mapInstanceId":"`+big+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("large body elsewhere: status %d", rec.Code)
	}
}

// fakeCases is the test double of the headless case runner.
type fakeCases struct{ got []byte }

func (c *fakeCases) RunCase(_ context.Context, yaml []byte) (CaseRunResult, error) {
	c.got = yaml
	if strings.Contains(string(yaml), "broken") {
		return CaseRunResult{ID: "x.broken", Err: "expectation failed"}, nil
	}
	return CaseRunResult{ID: "x.ok", Warnings: []string{"config hash differs"}}, nil
}

// P1-D16 (TR-25): RunRangeCase runs a case file headlessly and answers
// PASS, WARN or FAIL; it needs the GM key like every route.
func TestRunRangeCaseRoute(t *testing.T) {
	cases := &fakeCases{}
	f, _ := rangeFixture(t, func(c *DebugConfig) { c.Cases = cases })
	rec := f.call(RunRangeCaseMethod, `{"caseYaml":"id: x.ok\n"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var res RunCaseResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.ID != "x.ok" || res.Verdict != "WARN" || len(res.Warnings) != 1 || string(cases.got) != "id: x.ok\n" {
		t.Fatalf("reply %+v, runner got %q", res, cases.got)
	}
	rec = f.call(RunRangeCaseMethod, `{"caseYaml":"id: broken\n"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.Verdict != "FAIL" || res.Error == "" {
		t.Fatalf("failing case: %d %+v", rec.Code, res)
	}
	if rec := f.call(RunRangeCaseMethod, `{"caseYaml":""}`); rec.Code != http.StatusBadRequest {
		t.Errorf("empty case: status %d", rec.Code)
	}
	hdr := authed()
	delete(hdr, HeaderGMKey)
	cases.got = nil
	if rec := f.do(RunRangeCaseMethod, `{"caseYaml":"id: x.ok\n"}`, hdr); rec.Code != http.StatusUnauthorized || cases.got != nil {
		t.Errorf("without key: status %d, runner called %v", rec.Code, cases.got != nil)
	}
	if evs := f.tel.events(); len(evs) != 3 || fieldStr(evs[0], "operation") != RunRangeCaseMethod {
		t.Errorf("ops events %+v", evs)
	}
	// Without a runner the route is not served.
	if rec := newFixture(t).call(RunRangeCaseMethod, `{"caseYaml":"id: x\n"}`); rec.Code != http.StatusNotFound {
		t.Errorf("without runner: status %d", rec.Code)
	}
}
