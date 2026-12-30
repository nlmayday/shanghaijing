package gmapi

import (
	"net/http"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ISS-411①: DespawnEntity needs an instance and an entity (else 400 and no
// world call); a success and a world refusal each write one test-marked
// ops.action.executed naming the entity; the world's PERMISSION_DENIED
// (not GM-spawned) is 403, WORLD_NOT_IN_MAP 404.
func TestDespawnEntity(t *testing.T) {
	for name, body := range map[string]string{
		"no instance": `{"entityId":"11"}`,
		"no entity":   `{"mapInstanceId":"w01#1"}`,
	} {
		f := newFixture(t)
		if rec := f.call("DespawnEntity", body); rec.Code != http.StatusBadRequest || len(f.world.snapshot()) != 0 {
			t.Errorf("%s: status %d, %d world calls", name, rec.Code, len(f.world.snapshot()))
		}
	}
	f := newFixture(t)
	rec := f.call("DespawnEntity", `{"mapInstanceId":"w01#1","entityId":"11"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	ops := opsEvents(f)
	if len(ops) != 1 || fieldStr(ops[0], "result") != "SUCCESS" || fieldStr(ops[0], "operation") != "DespawnEntity" ||
		fieldStr(ops[0], "target") != "entity:w01#1/11" || !ops[0].TestMarked {
		t.Errorf("ops events %+v", ops)
	}
	for code, status := range map[pb.ErrorCode]int{
		pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED: http.StatusForbidden,
		pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP:  http.StatusNotFound,
	} {
		f := newFixture(t)
		f.world.err = port.Errorf(code, "refused")
		rec := f.call("DespawnEntity", `{"mapInstanceId":"w01#1","entityId":"11"}`)
		if rec.Code != status || errorCode(t, rec) != code {
			t.Errorf("%v: status %d %s", code, rec.Code, rec.Body.String())
		}
		ops := opsEvents(f)
		if len(ops) != 1 || fieldStr(ops[0], "result") != "REJECTED" || fieldStr(ops[0], "reason_code") != code.String() ||
			fieldStr(ops[0], "target") != "entity:w01#1/11" {
			t.Errorf("%v: ops events %+v", code, ops)
		}
	}
}
