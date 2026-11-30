package api

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// Login over HTTP returns READY with the session token; failures carry
// their own codes (try 2 of the playtest: wrong password and too many
// attempts are distinguishable).
func TestLoginHTTP(t *testing.T) {
	b := &fakeBackend{login: account.LoginResult{AccountID: 7, RealName: account.RealNameSkippedDev,
		Session: account.IssuedSession{Token: "tok", ExpiresAtMs: 99}}}
	s := NewAccountServer(b, log.Discard(), nil)
	rec := post(t, s, "Login", `{"accountName":"alice","password":"pw","deviceId":"d2","clientBuild":"b1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var resp pb.LoginResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.GetOutcome() != pb.LoginOutcome_LOGIN_OUTCOME_READY || resp.GetSessionToken() != "tok" || resp.GetAccountId() != "7" ||
		resp.GetSessionExpiresAtUnixMs() != 99 || resp.GetRealNameCheck() != pb.RealNameCheck_REAL_NAME_CHECK_SKIPPED_DEV {
		t.Errorf("resp %v", &resp)
	}
	if b.gotLogin.DeviceID != "d2" || b.gotLogin.RemoteIP != "203.0.113.7" {
		t.Errorf("backend got %+v", b.gotLogin)
	}
	for code, status := range map[pb.ErrorCode]int{
		pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS: http.StatusUnauthorized,
		pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_LOCKED:      http.StatusTooManyRequests,
		pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED:     http.StatusTooManyRequests,
		pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_FROZEN:      http.StatusForbidden,
		pb.ErrorCode_ERROR_CODE_UNAVAILABLE:              http.StatusServiceUnavailable,
	} {
		b.loginErr = &account.Error{Code: code, Detail: "x"}
		rec := post(t, s, "Login", `{"accountName":"alice","password":"pw"}`)
		if reply := errorReply(t, rec); rec.Code != status || reply.GetCode() != code {
			t.Errorf("%s: %d %v", code, rec.Code, reply)
		}
	}
}

// ConfirmTakeover reads only the takeover_token in the body, never the
// Authorization header (DEC-2026-115).
func TestConfirmTakeoverReadsOnlyBodyToken(t *testing.T) {
	b := &fakeBackend{takeoverErr: &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED}}
	s := NewAccountServer(b, log.Discard(), nil)
	req := httptest.NewRequest(http.MethodPost, AccountRoutePrefix+"ConfirmTakeover", strings.NewReader(`{"confirm":true}`))
	req.Header.Set("Authorization", "Bearer header-token")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if reply := errorReply(t, rec); rec.Code != http.StatusUnauthorized || reply.GetCode() != pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED {
		t.Errorf("%d %v", rec.Code, reply)
	}
	if b.gotTakeover != "" || !b.gotConfirm {
		t.Errorf("backend got token %q confirm %v", b.gotTakeover, b.gotConfirm)
	}
	b.takeoverErr = nil
	rec = post(t, s, "ConfirmTakeover", `{"takeoverToken":"body-token","confirm":true}`)
	if rec.Code != http.StatusOK || b.gotTakeover != "body-token" {
		t.Errorf("%d token %q", rec.Code, b.gotTakeover)
	}
}

// Behind a trusted proxy the client address comes from X-Real-IP; from
// anyone else the header is ignored.
func TestTrustedProxyClientIP(t *testing.T) {
	ip := TrustedProxyIP([]netip.Prefix{netip.MustParsePrefix("198.18.0.0/15")})
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.RemoteAddr = "198.18.2.3:4000"
	req.Header.Set("X-Real-IP", "2001:db8::1")
	if got := ip(req); got != "2001:db8::1" {
		t.Errorf("trusted proxy: %q", got)
	}
	req.Header.Set("X-Real-IP", "not-an-ip")
	if got := ip(req); got != "198.18.2.3" {
		t.Errorf("bad header: %q", got)
	}
	req.RemoteAddr = "203.0.113.9:4000"
	req.Header.Set("X-Real-IP", "198.51.100.1")
	if got := ip(req); got != "203.0.113.9" {
		t.Errorf("untrusted peer: %q", got)
	}
	req.RemoteAddr = "[2001:DB8:0:0::2]:443"
	if got := RemoteAddrIP(req); got != "2001:db8::2" {
		t.Errorf("ipv6 canonical form: %q", got)
	}
}

// A login that finds the account online answers TAKEOVER_REQUIRED with the
// takeover token and expiry and no session token (P1-B10).
func TestLoginTakeoverRequiredHTTP(t *testing.T) {
	b := &fakeBackend{login: account.LoginResult{AccountID: 7, Outcome: account.LoginTakeoverRequired,
		Takeover: account.IssuedTakeover{Token: "tko", ExpiresAtMs: 55}}}
	s := NewAccountServer(b, log.Discard(), nil)
	rec := post(t, s, "Login", `{"accountName":"alice","password":"pw","deviceId":"d2"}`)
	var resp pb.LoginResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %v", rec.Code, err)
	}
	if resp.GetOutcome() != pb.LoginOutcome_LOGIN_OUTCOME_TAKEOVER_REQUIRED || resp.GetTakeoverToken() != "tko" ||
		resp.GetTakeoverExpiresAtUnixMs() != 55 || resp.GetSessionToken() != "" || resp.GetSessionExpiresAtUnixMs() != 0 {
		t.Errorf("resp %v", &resp)
	}
}
