package gmapi

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-D09 workshop equipment part (tests first): EquipTestItem puts a piece
// from a test character's bag on through the formal equip handler and
// answers the panel before and after and the piece's budget recheck.

// fakeEquips records equip calls and answers err when set.
type fakeEquips struct {
	mu   sync.Mutex
	reqs []*pb.EquipTestItemRequest
	ops  []string
	err  error
}

func (f *fakeEquips) EquipTestItem(_ context.Context, by port.GMCaller, r *pb.EquipTestItemRequest) (*pb.EquipTestItemResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, proto.Clone(r).(*pb.EquipTestItemRequest))
	f.ops = append(f.ops, by.Operator)
	if f.err != nil {
		return nil, f.err
	}
	return &pb.EquipTestItemResponse{EquipSlot: "weapon",
		Result:      &pb.AssetCommandResult{RequestId: r.GetRequestId(), Result: pb.AssetResult_ASSET_RESULT_SUCCESS},
		PanelBefore: []*pb.StatEntry{{StatId: "ATK_MIN", Value: 10}}, PanelAfter: []*pb.StatEntry{{StatId: "ATK_MIN", Value: 25}},
		Budget: &pb.EquipmentBudget{WithinBudget: true}}, nil
}

func withEquips(e TestEquipper) func(*DebugConfig) { return func(c *DebugConfig) { c.Equips = e } }

const equipBody = `{"characterId":"11","requestId":"e1","itemId":"900","equipSlot":"weapon"}`

// One call with the request as sent; the ops target names the character,
// the item and the slot worn. Shape: character, request ID (≤128) and a
// positive item ID are required; the slot is optional.
func TestD09EquipTestItem(t *testing.T) {
	e := &fakeEquips{}
	f := newFixture(t, withEquips(e))
	rec := f.call("EquipTestItem", equipBody)
	if rec.Code != http.StatusOK || len(e.reqs) != 1 || e.ops[0] != testOperator || e.reqs[0].GetItemId() != "900" {
		t.Fatalf("status %d %s, calls %v", rec.Code, rec.Body.String(), e.reqs)
	}
	var resp pb.EquipTestItemResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.GetPanelAfter()) != 1 ||
		!resp.GetBudget().GetWithinBudget() {
		t.Errorf("response %v %v", &resp, err)
	}
	if ops := opsEvents(f); len(ops) != 1 || fieldStr(ops[0], "target") != "character:11 item:900 slot:weapon" ||
		fieldStr(ops[0], "operation") != "EquipTestItem" || !ops[0].TestMarked {
		t.Errorf("ops %+v", ops)
	}
	if rec := f.call("EquipTestItem", `{"characterId":"11","requestId":"e2","itemId":"900"}`); rec.Code != http.StatusOK {
		t.Errorf("no slot: status %d", rec.Code)
	}
	for name, body := range map[string]string{
		"no character": `{"requestId":"e1","itemId":"900"}`,
		"no request":   `{"characterId":"11","itemId":"900"}`,
		"no item":      `{"characterId":"11","requestId":"e1"}`,
		"bad item":     `{"characterId":"11","requestId":"e1","itemId":"x"}`,
		"bad slot":     `{"characterId":"11","requestId":"e1","itemId":"900","equipSlot":"a b"}`,
	} {
		before := len(e.reqs)
		if rec := f.call("EquipTestItem", body); rec.Code != http.StatusBadRequest || len(e.reqs) != before {
			t.Errorf("%s: status %d", name, rec.Code)
		}
	}
}

// A formal account is 403 GM_NOT_TEST_ACCOUNT with one REJECTED audit; the
// kernel's refusals (not in the bag, not equipment) come back as 400 with
// their code.
func TestD09EquipTestItemRefusals(t *testing.T) {
	for code, status := range map[pb.ErrorCode]int{
		pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT: http.StatusForbidden,
		pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND:     http.StatusBadRequest,
		pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH: http.StatusBadRequest,
		pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND: http.StatusNotFound,
	} {
		f := newFixture(t, withEquips(&fakeEquips{err: port.Errorf(code, "refused")}))
		rec := f.call("EquipTestItem", equipBody)
		if rec.Code != status || errorCode(t, rec) != code {
			t.Errorf("%s: status %d %s", code, rec.Code, rec.Body.String())
		}
		ops := opsEvents(f)
		if len(ops) != 1 || fieldStr(ops[0], "result") != "REJECTED" || fieldStr(ops[0], "reason_code") != code.String() ||
			fieldStr(ops[0], "target") != "character:11 item:900 slot:weapon" {
			t.Errorf("%s: ops %+v", code, ops)
		}
	}
}

// Without the hook the method is not routed, and the hook cannot be
// assembled with GM debug disabled.
func TestD09EquipTestItemDevOnly(t *testing.T) {
	f := newFixture(t)
	if rec := f.call("EquipTestItem", equipBody); rec.Code != http.StatusNotFound {
		t.Errorf("without a hook: status %d", rec.Code)
	}
	cfg := f.srv.cfg
	cfg.Equips, cfg.Disabled = &fakeEquips{}, true
	if _, err := NewDebugServer(cfg); err == nil {
		t.Error("test equips assembled with GM debug disabled")
	}
}
