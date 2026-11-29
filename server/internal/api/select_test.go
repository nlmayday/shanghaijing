package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// The roster card carries class, realm node, last map and last login and
// no score field of any kind; selection returns the ticket.
func TestListAndSelectHTTP(t *testing.T) {
	login := time.UnixMilli(1764400000000)
	b := &fakeBackend{roster: account.Roster{SlotCount: 4, OpenClasses: []string{"qmj"}, Characters: []account.CharacterView{{
		Character: account.Character{ID: 3, DisplayName: "青云", ClassID: "qmj", LastMapID: "w01", LastLoginAt: &login,
			Appearance: map[string]string{"preset_id": "default"}},
		RealmNode: 1, Online: true}}}}
	s := NewAccountServer(b, log.Discard(), nil)
	rec := postAuth(t, s, "ListCharacters", "tok", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(strings.ToLower(rec.Body.String()), "score") {
		t.Errorf("roster mentions a score: %s", rec.Body.String())
	}
	var resp pb.ListCharactersResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	c := resp.GetCharacters()[0]
	if resp.GetSlotCount() != 4 || resp.GetOpenClassIds()[0] != "qmj" || c.GetLastMapId() != "w01" ||
		c.GetLastLoginUnixMs() != login.UnixMilli() || c.GetRealmNode() != 1 || !c.GetOnline() {
		t.Errorf("resp %v", &resp)
	}
	rec = postAuth(t, s, "SelectCharacter", "tok", `{"characterId":"3"}`)
	var sel pb.SelectCharacterResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &sel); err != nil || rec.Code != http.StatusOK ||
		sel.GetConnectionTicket() != "tkt" || sel.GetTicketExpiresAtUnixMs() != 77 || b.gotSelect != 3 {
		t.Errorf("select %d %v %v", rec.Code, &sel, err)
	}
	rec = postAuth(t, s, "SelectCharacter", "tok", `{"characterId":"abc"}`)
	if reply := errorReply(t, rec); rec.Code != http.StatusNotFound || reply.GetCode() != pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND {
		t.Errorf("bad id %d %v", rec.Code, reply)
	}
	b.selectErr = &account.Error{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_ONLINE}
	rec = postAuth(t, s, "SelectCharacter", "tok", `{"characterId":"3"}`)
	if reply := errorReply(t, rec); rec.Code != http.StatusConflict || reply.GetCode() != pb.ErrorCode_ERROR_CODE_CHARACTER_ONLINE {
		t.Errorf("online %d %v", rec.Code, reply)
	}
}
