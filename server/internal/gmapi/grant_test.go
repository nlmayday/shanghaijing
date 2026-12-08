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

// fakeGranter records grant calls and answers err when set.
type fakeGranter struct {
	mu   sync.Mutex
	reqs []*pb.GrantTestItemsRequest
	err  error
}

func (f *fakeGranter) GrantTestItems(_ context.Context, _ port.GMCaller, r *pb.GrantTestItemsRequest) (*pb.GrantTestItemsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, proto.Clone(r).(*pb.GrantTestItemsRequest))
	if f.err != nil {
		return nil, f.err
	}
	return &pb.GrantTestItemsResponse{ViewRefreshed: true, Result: &pb.AssetCommandResult{RequestId: r.GetRequestId(),
		Operation: pb.AssetOperation_ASSET_OPERATION_GM_GRANT, Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}, nil
}

func withGrants(g ItemGranter) func(*DebugConfig) { return func(c *DebugConfig) { c.Grants = g } }

const grantBody = `{"characterId":"11","requestId":"g1",
	"stacks":[{"templateId":"mat_ref_lq","amount":"1500"},{"templateId":"pill_hp_1","amount":"20","slot":5},
		{"templateId":"mat_ref_zj","amount":"3","bound":true}],
	"equipment":[{"templateId":"eq_lq_wpn_qm","qualityId":"ling"},
		{"templateId":"eq_lq_ring","qualityId":"bao","aptitudeMicro":"1050000","affixes":[{"affixId":"aff_crit","tier":2}],"slot":9}]}`

// P2-S06: the grant is one call to the granter with the request as sent; the
// response is the granter's, and a test-marked ops.action.executed names the
// target character.
func TestGrantTestItemsCallsGranter(t *testing.T) {
	g := &fakeGranter{}
	f := newFixture(t, withGrants(g))
	rec := f.call("GrantTestItems", grantBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var resp pb.GrantTestItemsResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.GetViewRefreshed() || resp.GetResult().GetRequestId() != "g1" {
		t.Errorf("response %v", &resp)
	}
	if len(g.reqs) != 1 || len(g.reqs[0].GetStacks()) != 3 || len(g.reqs[0].GetEquipment()) != 2 ||
		g.reqs[0].GetStacks()[1].GetSlot() != 5 {
		t.Errorf("granter saw %v", g.reqs)
	}
	var ops int
	for _, e := range f.tel.events() {
		if e.Name == "ops.action.executed" {
			ops++
			if !e.TestMarked || fieldStr(e, "target") != "character:11" || fieldStr(e, "operation") != "GrantTestItems" {
				t.Errorf("ops event %+v", e)
			}
		}
	}
	if ops != 1 {
		t.Errorf("%d ops events", ops)
	}
}

// Malformed requests never reach the granter.
func TestGrantTestItemsShapeChecks(t *testing.T) {
	many := `{"characterId":"11","requestId":"g1","stacks":[` +
		strings.TrimSuffix(strings.Repeat(`{"templateId":"a","amount":"1"},`, maxGrantEntries+1), ",") + `]}`
	for name, body := range map[string]string{
		"no character":   `{"requestId":"g1","stacks":[{"templateId":"a","amount":"1"}]}`,
		"bad character":  `{"characterId":"x","requestId":"g1","stacks":[{"templateId":"a","amount":"1"}]}`,
		"no request id":  `{"characterId":"11","stacks":[{"templateId":"a","amount":"1"}]}`,
		"long request":   `{"characterId":"11","requestId":"` + strings.Repeat("r", maxGrantRequestID+1) + `","stacks":[{"templateId":"a","amount":"1"}]}`,
		"nothing":        `{"characterId":"11","requestId":"g1"}`,
		"zero amount":    `{"characterId":"11","requestId":"g1","stacks":[{"templateId":"a","amount":"0"}]}`,
		"no template":    `{"characterId":"11","requestId":"g1","stacks":[{"amount":"1"}]}`,
		"no quality":     `{"characterId":"11","requestId":"g1","equipment":[{"templateId":"eq"}]}`,
		"too many":       many,
		"not json proto": `{"characterId":11`,
	} {
		g := &fakeGranter{}
		f := newFixture(t, withGrants(g))
		rec := f.call("GrantTestItems", body)
		if rec.Code != http.StatusBadRequest || len(g.reqs) != 0 {
			t.Errorf("%s: status %d, %d grants", name, rec.Code, len(g.reqs))
		}
	}
}

// The asset result's refusal comes back as an ErrorReply with its code: a
// non-test account is 403 GM_NOT_TEST_ACCOUNT, a full bag 400 BAG_FULL, an
// undecided commit 503.
func TestGrantTestItemsRefusalCodes(t *testing.T) {
	for code, status := range map[pb.ErrorCode]int{
		pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT: http.StatusForbidden,
		pb.ErrorCode_ERROR_CODE_BAG_FULL:            http.StatusBadRequest,
		pb.ErrorCode_ERROR_CODE_TIMEOUT:             http.StatusServiceUnavailable,
	} {
		g := &fakeGranter{err: port.Errorf(code, "refused")}
		f := newFixture(t, withGrants(g))
		rec := f.call("GrantTestItems", grantBody)
		if rec.Code != status || errorCode(t, rec) != code {
			t.Errorf("%s: status %d %s, want %d", code, rec.Code, rec.Body.String(), status)
		}
	}
}

// GM key and session headers are required like any GM command.
func TestGrantTestItemsNeedsGMKey(t *testing.T) {
	g := &fakeGranter{}
	f := newFixture(t, withGrants(g))
	rec := f.do("GrantTestItems", grantBody, map[string]string{HeaderSession: testSession, HeaderOperator: testOperator})
	if rec.Code != http.StatusUnauthorized || len(g.reqs) != 0 {
		t.Errorf("status %d, %d grants", rec.Code, len(g.reqs))
	}
}

// Without a granter (formal assemblies) the method does not exist, and a
// granter cannot be assembled with GM debug disabled.
func TestGrantTestItemsAbsentWithoutGranter(t *testing.T) {
	f := newFixture(t)
	if rec := f.call("GrantTestItems", grantBody); rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
	_, err := NewDebugServer(DebugConfig{Token: testGMKey, World: &fakeWorld{}, Telemetry: &capture{t: t},
		Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)), Log: log.Discard(), SessionIdle: idle,
		LogRetention: 10, Disabled: true, Grants: &fakeGranter{}})
	if err == nil {
		t.Fatal("NewDebugServer accepted a granter with GM debug disabled")
	}
}
