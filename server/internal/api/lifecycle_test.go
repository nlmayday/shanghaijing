package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// lifecycleBackend adds the P2-B16 deletion methods to fakeBackend.
type lifecycleBackend struct {
	fakeBackend
	lifecycles  []account.LifecycleView
	view        account.DeleteView
	gotReverify account.ReverifyInput
	gotDelete   account.DeleteInput
	gotRestore  account.RestoreInput
	deleteErr   error
}

func (b *lifecycleBackend) ListCharacterLifecycles(context.Context, account.Principal) ([]account.LifecycleView, error) {
	return b.lifecycles, nil
}

func (b *lifecycleBackend) GetDeleteView(_ context.Context, _ account.Principal, id int64) (account.DeleteView, error) {
	return b.view, nil
}

func (b *lifecycleBackend) ReverifyIdentity(_ context.Context, _ account.Principal, in account.ReverifyInput) (account.IssuedReverify, error) {
	b.gotReverify = in
	return account.IssuedReverify{Token: "rv-tok", ExpiresAtMs: 99}, nil
}

func (b *lifecycleBackend) DeleteCharacter(_ context.Context, _ account.Principal, in account.DeleteInput) (account.LifecycleView, error) {
	b.gotDelete = in
	return account.LifecycleView{CharacterID: in.CharacterID, State: account.LifecyclePendingDelete,
		PurgeAt: time.UnixMilli(2000), DeletedAt: time.UnixMilli(1000)}, b.deleteErr
}

func (b *lifecycleBackend) RestoreCharacter(_ context.Context, _ account.Principal, in account.RestoreInput) (account.LifecycleView, account.CharacterView, error) {
	b.gotRestore = in
	return account.LifecycleView{CharacterID: in.CharacterID, State: account.LifecycleActive},
		account.CharacterView{Character: account.Character{ID: in.CharacterID, DisplayName: "青云"}, RealmNode: 1}, nil
}

// P2-B16: the five deletion routes of account.proto map to the backend;
// lifecycles carry absolute times; the password reaches the backend only.
func TestLifecycleRoutesHTTP(t *testing.T) {
	b := &lifecycleBackend{
		lifecycles: []account.LifecycleView{{CharacterID: 3, State: account.LifecyclePendingDelete, PurgeAt: time.UnixMilli(5000),
			DeletedAt: time.UnixMilli(4000), NoSlot: true}, {CharacterID: 4, State: account.LifecycleActive}},
		view: account.DeleteView{CharacterID: 4, Name: "紫霞", RecycleDays: 7, Blocks: []string{account.BlockOnline, account.BlockQuota},
			Quota: account.DeleteQuota{Used: 3, Limit: 3, WindowDays: 30, NextAvailableAt: time.UnixMilli(7000)}},
	}
	s := NewAccountServer(b, log.Discard(), nil)
	var ls pb.ListCharacterLifecyclesResponse
	decodeOK(t, postAuth(t, s, "ListCharacterLifecycles", "tok", `{}`), &ls)
	if l := ls.GetLifecycles(); len(l) != 2 || l[0].GetState() != pb.CharacterLifecycleState_CHARACTER_LIFECYCLE_STATE_PENDING_DELETE ||
		l[0].GetPurgeAtUnixMs() != 5000 || l[0].GetDeletedAtUnixMs() != 4000 ||
		l[0].GetRestoreBlock() != pb.RestoreBlockReason_RESTORE_BLOCK_REASON_NO_SLOT ||
		l[1].GetState() != pb.CharacterLifecycleState_CHARACTER_LIFECYCLE_STATE_ACTIVE || l[1].GetPurgeAtUnixMs() != 0 {
		t.Errorf("lifecycles %v", &ls)
	}
	var vw pb.GetCharacterDeleteViewResponse
	decodeOK(t, postAuth(t, s, "GetCharacterDeleteView", "tok", `{"characterId":"4"}`), &vw)
	if v := vw.GetView(); v.GetName() != "紫霞" || v.GetRecycleDays() != 7 || len(v.GetBlocks()) != 2 ||
		v.GetBlocks()[1] != pb.DeleteBlockReason_DELETE_BLOCK_REASON_QUOTA || v.GetQuota().GetNextAvailableAtUnixMs() != 7000 {
		t.Errorf("view %v", &vw)
	}
	var rv pb.ReverifyIdentityResponse
	decodeOK(t, postAuth(t, s, "ReverifyIdentity", "tok",
		`{"requestId":"q1","password":"Zq7-hunter-Pw","purpose":"REVERIFY_PURPOSE_DELETE_CHARACTER","characterId":"4","deviceId":"d"}`), &rv)
	if rv.GetReverifyToken() != "rv-tok" || rv.GetExpiresAtUnixMs() != 99 || b.gotReverify.Password != "Zq7-hunter-Pw" ||
		b.gotReverify.Purpose != account.ReverifyPurposeDelete || b.gotReverify.CharacterID != 4 {
		t.Errorf("reverify %v %+v", &rv, b.gotReverify)
	}
	var del pb.DeleteCharacterResponse
	decodeOK(t, postAuth(t, s, "DeleteCharacter", "tok", `{"requestId":"q2","characterId":"4","confirmName":"紫霞","reverifyToken":"rv-tok"}`), &del)
	if del.GetLifecycle().GetPurgeAtUnixMs() != 2000 || b.gotDelete.ConfirmName != "紫霞" || b.gotDelete.ReverifyToken != "rv-tok" {
		t.Errorf("delete %v %+v", &del, b.gotDelete)
	}
	var rs pb.RestoreCharacterResponse
	decodeOK(t, postAuth(t, s, "RestoreCharacter", "tok", `{"requestId":"q3","characterId":"4"}`), &rs)
	if rs.GetCharacter().GetName() != "青云" || rs.GetLifecycle().GetState() != pb.CharacterLifecycleState_CHARACTER_LIFECYCLE_STATE_ACTIVE {
		t.Errorf("restore %v", &rs)
	}
	for code, status := range map[pb.ErrorCode]int{
		pb.ErrorCode_ERROR_CODE_AUTH_REVERIFY_REQUIRED:         http.StatusUnauthorized,
		pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_QUOTA:         http.StatusConflict,
		pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE:       http.StatusConflict,
		pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_NAME_MISMATCH: http.StatusBadRequest,
	} {
		b.deleteErr = &account.Error{Code: code}
		rec := postAuth(t, s, "DeleteCharacter", "tok", `{"requestId":"q2","characterId":"4"}`)
		if reply := errorReply(t, rec); rec.Code != status || reply.GetCode() != code {
			t.Errorf("%s: %d %v", code, rec.Code, reply)
		}
	}
}

func decodeOK(t *testing.T, rec *httptest.ResponseRecorder, m proto.Message) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if err := protojson.Unmarshal(rec.Body.Bytes(), m); err != nil {
		t.Fatal(err)
	}
}
