package gmapi

import (
	"net/http"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 总指挥 2026-12-31 ②: PlaceDummy's optional template_id reaches the world
// as given and names the template in the ops target; one longer than an ID
// is GM_CONFIG_ID_UNKNOWN with no world call (the world refuses unknown and
// draft templates itself).
func TestPlaceDummyTemplate(t *testing.T) {
	f := newFixture(t)
	rec := f.call("PlaceDummy", `{"mapInstanceId":"range#7","position":{"xMm":1,"yMm":2},"hpMax":"6000","defense":"0",`+
		`"fightsBack":true,"moves":true,"templateId":"m208"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	calls := f.world.snapshot()
	if len(calls) != 1 || calls[0].req.(*pb.PlaceDummyRequest).GetTemplateId() != "m208" {
		t.Fatalf("world calls %+v", calls)
	}
	ops := opsEvents(f)
	if len(ops) != 1 || fieldStr(ops[0], "target") != "instance:range#7 template:m208" {
		t.Errorf("ops events %+v", ops)
	}
	f = newFixture(t)
	rec = f.call("PlaceDummy", `{"mapInstanceId":"range#7","position":{"xMm":1,"yMm":2},"hpMax":"6000","templateId":"`+
		strings.Repeat("m", maxIDText+1)+`"}`)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN || len(f.world.snapshot()) != 0 {
		t.Errorf("long template_id: status %d %s, %d world calls", rec.Code, rec.Body.String(), len(f.world.snapshot()))
	}
}
