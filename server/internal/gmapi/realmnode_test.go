package gmapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// fakeNodeSetter records SetTestRealmNode calls and answers err when set.
type fakeNodeSetter struct {
	mu   sync.Mutex
	reqs []*pb.SetTestRealmNodeRequest
	by   []port.GMCaller
	err  error
}

func (f *fakeNodeSetter) SetTestRealmNode(_ context.Context, by port.GMCaller, r *pb.SetTestRealmNodeRequest) (*pb.SetTestRealmNodeResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, proto.Clone(r).(*pb.SetTestRealmNodeRequest))
	f.by = append(f.by, by)
	if f.err != nil {
		return nil, f.err
	}
	return &pb.SetTestRealmNodeResponse{FromNode: 1, ToNode: r.GetNode(), ProgressRefreshed: true,
		Result: &pb.AssetCommandResult{RequestId: r.GetRequestId(),
			Operation: pb.AssetOperation_ASSET_OPERATION_GM_SET_REALM_NODE, Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}, nil
}

func withRealmNodes(s RealmNodeSetter) func(*DebugConfig) {
	return func(c *DebugConfig) { c.RealmNodes = s }
}

const realmNodeBody = `{"characterId":"11","requestId":"n1","node":3}`

// P2-S06b: one call to the setter with the request as sent and the GM
// operator; the response is the setter's; the call's test-marked
// ops.action.executed names the operator, the character and the nodes
// from and to.
func TestSetTestRealmNodeCallsSetter(t *testing.T) {
	s := &fakeNodeSetter{}
	f := newFixture(t, withRealmNodes(s))
	rec := f.call(RealmNodeMethod, realmNodeBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var resp pb.SetTestRealmNodeResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.GetToNode() != 3 || resp.GetFromNode() != 1 || resp.GetResult().GetRequestId() != "n1" {
		t.Errorf("response %v", &resp)
	}
	if len(s.reqs) != 1 || s.reqs[0].GetNode() != 3 || s.by[0].Operator != testOperator {
		t.Errorf("setter saw %v by %v", s.reqs, s.by)
	}
	var ops int
	for _, e := range f.tel.events() {
		if e.Name != "ops.action.executed" {
			continue
		}
		ops++
		if !e.TestMarked || fieldStr(e, "target") != "character:11 node:1->3" ||
			fieldStr(e, "operation") != RealmNodeMethod || fieldStr(e, "operator") != testOperator ||
			fieldStr(e, "result") != "SUCCESS" {
			t.Errorf("ops event %+v", e)
		}
	}
	if ops != 1 {
		t.Errorf("%d ops events", ops)
	}
}

// Malformed requests never reach the setter.
func TestSetTestRealmNodeShapeChecks(t *testing.T) {
	for name, body := range map[string]string{
		"no character":  `{"requestId":"n1","node":3}`,
		"bad character": `{"characterId":"x","requestId":"n1","node":3}`,
		"no request id": `{"characterId":"11","node":3}`,
		"long request":  `{"characterId":"11","requestId":"` + strings.Repeat("r", maxGrantRequestID+1) + `","node":3}`,
		"node 0":        `{"characterId":"11","requestId":"n1"}`,
		"not json":      `{"characterId":11`,
	} {
		s := &fakeNodeSetter{}
		f := newFixture(t, withRealmNodes(s))
		rec := f.call(RealmNodeMethod, body)
		if rec.Code != http.StatusBadRequest || len(s.reqs) != 0 {
			t.Errorf("%s: status %d, %d calls", name, rec.Code, len(s.reqs))
		}
	}
}

// Refusals come back as ErrorReply with their code: a formal account is
// 403 GM_NOT_TEST_ACCOUNT, a node outside the configuration 400
// GM_VALUE_OUT_OF_RANGE, a reused request_id 400 REQUEST_ID_REUSED, an
// unknown character 404.
func TestSetTestRealmNodeRefusalCodes(t *testing.T) {
	for code, status := range map[pb.ErrorCode]int{
		pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT:   http.StatusForbidden,
		pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE: http.StatusBadRequest,
		pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED:     http.StatusBadRequest,
		pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND:   http.StatusNotFound,
	} {
		s := &fakeNodeSetter{err: port.Errorf(code, "refused")}
		f := newFixture(t, withRealmNodes(s))
		rec := f.call(RealmNodeMethod, realmNodeBody)
		if rec.Code != status || errorCode(t, rec) != code {
			t.Errorf("%s: status %d %s, want %d", code, rec.Code, rec.Body.String(), status)
		}
		for _, e := range f.tel.events() {
			if e.Name == "ops.action.executed" && (fieldStr(e, "result") != "REJECTED" || fieldStr(e, "target") != "character:11") {
				t.Errorf("%s: ops event %+v", code, e)
			}
		}
	}
}

// The GM key is required like any GM command: without it or with a wrong
// one the setter is never called.
func TestSetTestRealmNodeNeedsGMKey(t *testing.T) {
	for name, key := range map[string]string{"missing": "", "wrong": strings.Repeat("x", minKeyLen)} {
		s := &fakeNodeSetter{}
		f := newFixture(t, withRealmNodes(s))
		h := map[string]string{HeaderSession: testSession, HeaderOperator: testOperator}
		if key != "" {
			h[HeaderGMKey] = key
		}
		rec := f.do(RealmNodeMethod, realmNodeBody, h)
		if rec.Code != http.StatusUnauthorized || len(s.reqs) != 0 {
			t.Errorf("%s key: status %d, %d calls", name, rec.Code, len(s.reqs))
		}
	}
}

// Without a setter (formal assemblies) the method does not exist, and a
// setter cannot be assembled with GM debug disabled.
func TestSetTestRealmNodeAbsentWithoutSetter(t *testing.T) {
	f := newFixture(t)
	if rec := f.call(RealmNodeMethod, realmNodeBody); rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
	_, err := NewDebugServer(DebugConfig{Token: testGMKey, World: &fakeWorld{}, Telemetry: &capture{t: t},
		Clock: clock.NewFake(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)), Log: log.Discard(), SessionIdle: idle,
		LogRetention: 10, Disabled: true, RealmNodes: &fakeNodeSetter{}})
	if err == nil {
		t.Fatal("NewDebugServer accepted a realm node setter with GM debug disabled")
	}
}
