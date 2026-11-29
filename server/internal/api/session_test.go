package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// Logout takes the token from Authorization: Bearer, never the body.
func TestLogoutHTTP(t *testing.T) {
	b := &fakeBackend{}
	s := NewAccountServer(b, log.Discard(), nil)
	req := httptest.NewRequest(http.MethodPost, AccountRoutePrefix+"Logout", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer tok-1")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || b.gotLogout != "tok-1" {
		t.Errorf("%d token %q", rec.Code, b.gotLogout)
	}
	b.logoutErr = &account.Error{Code: pb.ErrorCode_ERROR_CODE_UNAVAILABLE}
	rec = post(t, s, "Logout", `{}`)
	if reply := errorReply(t, rec); rec.Code != http.StatusServiceUnavailable || b.gotLogout != "" ||
		reply.GetCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Errorf("%d %v token %q", rec.Code, reply, b.gotLogout)
	}
}
