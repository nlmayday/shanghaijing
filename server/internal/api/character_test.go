package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

func postAuth(t *testing.T, h http.Handler, method, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, AccountRoutePrefix+method, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// CreateCharacter needs a session; the card carries class, realm node and
// appearance; validation codes pass through with the field.
func TestCreateCharacterHTTP(t *testing.T) {
	b := &fakeBackend{created: account.Character{ID: 9, DisplayName: "青云", ClassID: "qmj",
		Appearance: map[string]string{"preset_id": "default"}}}
	s := NewAccountServer(b, log.Discard(), nil)
	rec := postAuth(t, s, "CreateCharacter", "tok", `{"requestId":"r1","name":"青云","classId":"qmj","appearance":{"presetId":"default"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var resp pb.CreateCharacterResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	c := resp.GetCharacter()
	if c.GetCharacterId() != "9" || c.GetRealmNode() != 1 || c.GetClassId() != "qmj" || c.GetAppearance().GetPresetId() != "default" {
		t.Errorf("card %v", c)
	}
	if b.gotToken != "tok" || b.gotCreate.RequestID != "r1" || b.gotCreate.PresetID != "default" {
		t.Errorf("backend got %q %+v", b.gotToken, b.gotCreate)
	}
	b.createErr = &account.Error{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LENGTH, Field: "name"}
	rec = postAuth(t, s, "CreateCharacter", "tok", `{"requestId":"r2","name":"青"}`)
	if reply := errorReply(t, rec); rec.Code != http.StatusBadRequest || reply.GetFieldPaths()[0] != "name" {
		t.Errorf("%d %v", rec.Code, reply)
	}
	b.createErr = &account.Error{Code: pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED, Field: "request_id"}
	rec = postAuth(t, s, "CreateCharacter", "tok", `{"requestId":"r1","name":"白鹤"}`)
	if reply := errorReply(t, rec); rec.Code != http.StatusConflict || reply.GetCode() != pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED {
		t.Errorf("reused request id: %d %v", rec.Code, reply)
	}
	b.authErr = &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID}
	rec = postAuth(t, s, "CreateCharacter", "", `{}`)
	if reply := errorReply(t, rec); rec.Code != http.StatusUnauthorized || reply.GetCode() != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID {
		t.Errorf("no session: %d %v", rec.Code, reply)
	}
}
