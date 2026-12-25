package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

type fakePortal struct {
	servers []account.ServerEntry
	notices []announce.Entry
}

func (f fakePortal) Servers() []account.ServerEntry { return f.servers }
func (f fakePortal) Agreement() account.AgreementRules {
	return account.AgreementRules{Version: 2, DocumentKey: "loc.agreement.v2.body"}
}
func (f fakePortal) Announcements() []announce.Entry { return f.notices }

var tPub = time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)

func portalServer(b *fakeBackend) *AccountServer {
	return NewAccountServer(b, log.Discard(), nil).WithPortal(fakePortal{
		servers: []account.ServerEntry{
			{ID: "s1", NameKey: "loc.server.s1.name", Status: account.ServerNew, Recommended: true, SortOrder: 1, Current: true},
			{ID: "s2", NameKey: "loc.server.s2.name", Status: account.ServerMaintenance, SortOrder: 2},
		},
		notices: []announce.Entry{
			{ID: "100", Title: "维护", Body: "今晚维护", Priority: 7, PublishedAt: tPub, ExpiresAt: tPub.Add(time.Hour)},
			{ID: "notice_p2_welcome", TitleKey: "loc.notice.w.title", BodyKey: "loc.notice.w.body", Priority: 1, PublishedAt: tPub},
		},
	})
}

func portalPost(t *testing.T, h http.Handler, method, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, AccountRoutePrefix+method, strings.NewReader(body))
	req.RemoteAddr = "203.0.113.7:5555"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// jsonKeys collects every object key in a JSON document (nested too).
func jsonKeys(t *testing.T, raw []byte) []string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var walk func(any)
	walk = func(x any) {
		switch y := x.(type) {
		case map[string]any:
			for k, c := range y {
				seen[k] = true
				walk(c)
			}
		case []any:
			for _, c := range y {
				walk(c)
			}
		}
	}
	walk(v)
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Contract (P2-B18): the server list is readable before login; each server
// carries its ID, name key, status and recommendation from configuration;
// without a session no character counts are given. The response names
// nothing but these fields (no host, address or dependency detail,
// DEC-2026-117①).
func TestListServersBeforeLogin(t *testing.T) {
	b := &fakeBackend{}
	rec := portalPost(t, portalServer(b), "ListServers", `{}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	want := `{"servers":[{"serverId":"s1","nameKey":"loc.server.s1.name","status":"SERVER_STATUS_NEW","recommended":true},` +
		`{"serverId":"s2","nameKey":"loc.server.s2.name","status":"SERVER_STATUS_MAINTENANCE"}]}`
	if !jsonEqual(t, rec.Body.Bytes(), want) {
		t.Errorf("body %s", rec.Body)
	}
	if b.gotToken != "" {
		t.Error("no token, yet the session was looked up")
	}
}

// With a valid session the current server carries the account's character
// count and character_counts_included is true; other servers count 0.
func TestListServersWithSessionCountsCharacters(t *testing.T) {
	b := &fakeBackend{roster: account.Roster{Characters: make([]account.CharacterView, 3)}}
	rec := portalPost(t, portalServer(b), "ListServers", `{}`, "tok")
	var resp pb.ListServersResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, err)
	}
	if !resp.GetCharacterCountsIncluded() || resp.GetServers()[0].GetCharacterCount() != 3 || resp.GetServers()[1].GetCharacterCount() != 0 {
		t.Errorf("counts %v", &resp)
	}
	if b.gotToken != "tok" {
		t.Errorf("token %q", b.gotToken)
	}
}

// An invalid or expired session does not fail the pre-login read: the list
// comes back without counts.
func TestListServersWithInvalidSessionOmitsCounts(t *testing.T) {
	b := &fakeBackend{authErr: &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID}}
	rec := portalPost(t, portalServer(b), "ListServers", `{}`, "stale")
	var resp pb.ListServersResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, err)
	}
	if resp.GetCharacterCountsIncluded() || len(resp.GetServers()) != 2 {
		t.Errorf("resp %v", &resp)
	}
}

// Contract: announcements before login, in the board's order, with the
// title key or title, body key or body, publish time, priority and expiry.
func TestListAnnouncements(t *testing.T) {
	rec := portalPost(t, portalServer(&fakeBackend{}), "ListAnnouncements", `{}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	pub, exp := tPub.UnixMilli(), tPub.Add(time.Hour).UnixMilli()
	want := `{"announcements":[{"announcementId":"100","title":"维护","body":"今晚维护","publishedAtUnixMs":"` +
		itoa(pub) + `","priority":7,"expiresAtUnixMs":"` + itoa(exp) + `"},` +
		`{"announcementId":"notice_p2_welcome","titleKey":"loc.notice.w.title","bodyKey":"loc.notice.w.body",` +
		`"publishedAtUnixMs":"` + itoa(pub) + `","priority":1}]}`
	if !jsonEqual(t, rec.Body.Bytes(), want) {
		t.Errorf("body %s", rec.Body)
	}
}

// Contract: the current agreement version and document key, before login.
func TestGetRegistrationAgreement(t *testing.T) {
	rec := portalPost(t, portalServer(&fakeBackend{}), "GetRegistrationAgreement", `{}`, "")
	if rec.Code != http.StatusOK || !jsonEqual(t, rec.Body.Bytes(), `{"agreementVersion":2,"documentKey":"loc.agreement.v2.body"}`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// Register passes the accepted agreement version to the service; the
// service's refusal is a 400 with the code and the field.
func TestRegisterCarriesAgreementVersion(t *testing.T) {
	b := &fakeBackend{}
	s := portalServer(b)
	rec := portalPost(t, s, "Register", `{"accountName":"alice","password":"Zq7-hunter-Pw","agreementVersion":2}`, "")
	if rec.Code != http.StatusOK || b.gotRegister.AgreementVersion != 2 {
		t.Errorf("%d %+v", rec.Code, b.gotRegister)
	}
	b.regErr = &account.Error{Code: pb.ErrorCode_ERROR_CODE_ACCOUNT_AGREEMENT_REQUIRED, Field: "agreement_version"}
	rec = portalPost(t, s, "Register", `{"accountName":"alice","password":"Zq7-hunter-Pw"}`, "")
	reply := errorReply(t, rec)
	if rec.Code != http.StatusBadRequest || reply.GetCode() != pb.ErrorCode_ERROR_CODE_ACCOUNT_AGREEMENT_REQUIRED ||
		!reflect.DeepEqual(reply.GetFieldPaths(), []string{"agreement_version"}) {
		t.Errorf("refusal %d %v", rec.Code, reply)
	}
}

// Input checks are the account interface's: POST only, protojson bodies
// with no unknown fields, the body size limit.
func TestPortalInputChecks(t *testing.T) {
	s := portalServer(&fakeBackend{})
	for _, m := range []string{"ListServers", "ListAnnouncements", "GetRegistrationAgreement"} {
		if rec := portalPost(t, s, m, `{"noSuchField":1}`, ""); rec.Code != http.StatusBadRequest ||
			errorReply(t, rec).GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Errorf("%s unknown field: %d", m, rec.Code)
		}
		req := httptest.NewRequest(http.MethodGet, AccountRoutePrefix+m, nil)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s GET: %d", m, rec.Code)
		}
	}
}

// Without a portal the three methods are not routed.
func TestPortalRoutesNeedPortal(t *testing.T) {
	s := NewAccountServer(&fakeBackend{}, log.Discard(), nil)
	if rec := post(t, s, "ListServers", `{}`); rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
}

func itoa(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func jsonEqual(t *testing.T, got []byte, want string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatalf("got %s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("want %s: %v", want, err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Logf("keys %v", jsonKeys(t, got))
		return false
	}
	return true
}
