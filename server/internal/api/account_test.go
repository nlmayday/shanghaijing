package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

type fakeBackend struct {
	gotRegister account.RegisterInput
	regErr      error
	gotLogin    account.LoginInput
	login       account.LoginResult
	loginErr    error
	gotTakeover string
	gotConfirm  bool
	takeoverErr error
	gotLogout   string
	logoutErr   error
	authErr     error
	gotToken    string
	gotCreate   account.CreateCharacterInput
	created     account.Character
	createErr   error
	roster      account.Roster
	listErr     error
	gotSelect   int64
	selectErr   error
}

func (f *fakeBackend) Authenticate(_ context.Context, token string) (account.Principal, error) {
	f.gotToken = token
	return account.Principal{AccountID: 5}, f.authErr
}

func (f *fakeBackend) CreateCharacter(_ context.Context, p account.Principal, in account.CreateCharacterInput) (account.Character, error) {
	f.gotCreate = in
	return f.created, f.createErr
}

func (f *fakeBackend) InitialRealmNode() int { return 1 }

func (f *fakeBackend) ListCharacters(context.Context, account.Principal) (account.Roster, error) {
	return f.roster, f.listErr
}

func (f *fakeBackend) SelectCharacter(_ context.Context, _ account.Principal, id int64) (account.IssuedTicket, error) {
	f.gotSelect = id
	return account.IssuedTicket{Ticket: "tkt", ExpiresAtMs: 77}, f.selectErr
}

func (f *fakeBackend) Logout(_ context.Context, token string) error {
	f.gotLogout = token
	return f.logoutErr
}

func (f *fakeBackend) Login(_ context.Context, in account.LoginInput) (account.LoginResult, error) {
	f.gotLogin = in
	return f.login, f.loginErr
}

func (f *fakeBackend) ConfirmTakeover(_ context.Context, token string, confirm bool) (account.IssuedSession, error) {
	f.gotTakeover, f.gotConfirm = token, confirm
	return account.IssuedSession{}, f.takeoverErr
}

func (f *fakeBackend) Register(_ context.Context, in account.RegisterInput) (int64, error) {
	f.gotRegister = in
	if f.regErr != nil {
		return 0, f.regErr
	}
	return 42, nil
}

func post(t *testing.T, h http.Handler, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, AccountRoutePrefix+method, strings.NewReader(body))
	req.RemoteAddr = "203.0.113.7:5555"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorReply(t *testing.T, rec *httptest.ResponseRecorder) *pb.ErrorReply {
	t.Helper()
	var reply pb.ErrorReply
	if err := protojson.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("status %d body %q is not an ErrorReply: %v", rec.Code, rec.Body.String(), err)
	}
	return &reply
}

// Register over HTTP: success returns the account id; the backend sees the
// fields and the client address.
func TestRegisterHTTP(t *testing.T) {
	var logs bytes.Buffer
	b := &fakeBackend{}
	s := NewAccountServer(b, log.New(&logs, slog.LevelDebug), nil)
	rec := post(t, s, "Register", `{"requestId":"r1","accountName":"alice","password":"Zq7-hunter-Pw","deviceId":"d1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var resp pb.RegisterResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.GetAccountId() != "42" {
		t.Errorf("resp %v %v", resp.GetAccountId(), err)
	}
	if b.gotRegister.Password != "Zq7-hunter-Pw" || b.gotRegister.RemoteIP != "203.0.113.7" || b.gotRegister.DeviceID != "d1" {
		t.Errorf("backend got %+v", b.gotRegister)
	}
	b.regErr = &account.Error{Code: pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_LENGTH, Field: "password", Detail: "length"}
	rec = post(t, s, "Register", `{"accountName":"alice","password":"Zq7-hunter-Pw"}`)
	reply := errorReply(t, rec)
	if rec.Code != http.StatusBadRequest || reply.GetCode() != pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_LENGTH ||
		len(reply.GetFieldPaths()) != 1 || reply.GetFieldPaths()[0] != "password" {
		t.Errorf("field error: %d %v", rec.Code, reply)
	}
	if strings.Contains(logs.String(), "Zq7-hunter-Pw") {
		t.Error("password logged")
	}
}

// Every 4xx/5xx carries an ErrorReply (DEC-2026-115), including transport
// failures and internal errors, which never leak their message.
func TestAccountErrorsAlwaysCarryErrorReply(t *testing.T) {
	b := &fakeBackend{regErr: errors.New("pq: secret internal detail")}
	s := NewAccountServer(b, log.Discard(), nil)
	cases := []struct {
		name   string
		rec    *httptest.ResponseRecorder
		status int
		code   pb.ErrorCode
	}{
		{"internal", post(t, s, "Register", `{}`), http.StatusInternalServerError, pb.ErrorCode_ERROR_CODE_INTERNAL},
		{"bad json", post(t, s, "Register", `{"password":`), http.StatusBadRequest, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		{"unknown method", post(t, s, "Nope", `{}`), http.StatusNotFound, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED},
		{"too large", post(t, s, "Register", `{"accountName":"`+strings.Repeat("a", maxBodyBytes)+`"}`), http.StatusRequestEntityTooLarge, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
	}
	for _, c := range cases {
		reply := errorReply(t, c.rec)
		if c.rec.Code != c.status || reply.GetCode() != c.code {
			t.Errorf("%s: %d %v", c.name, c.rec.Code, reply)
		}
		if strings.Contains(c.rec.Body.String(), "secret internal detail") {
			t.Errorf("%s: internal detail leaked", c.name)
		}
	}
	req := httptest.NewRequest(http.MethodGet, AccountRoutePrefix+"Register", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if reply := errorReply(t, rec); rec.Code != http.StatusMethodNotAllowed || reply.GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Errorf("GET: %d %v", rec.Code, reply)
	}
}
