package gmapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// getProfile GETs (or other method) a profile path with the GM key or not.
func getProfile(f *fixture, method, path string, key bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if key {
		req.Header.Set(HeaderGMKey, testGMKey)
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, req)
	return rec
}

// ISS-170: the world loop profile under load comes from the Go runtime's
// profiles on the GM port: dev and test assemblies only, GM key, GET only.
func TestProfilesNeedKeyAndGET(t *testing.T) {
	f := newFixture(t, func(c *DebugConfig) { c.Profiles = true })
	if rec := getProfile(f, http.MethodGet, ProfilePathPrefix+"heap", false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no key: %d, want 401", rec.Code)
	}
	if rec := getProfile(f, http.MethodPost, ProfilePathPrefix+"heap", true); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d, want 405", rec.Code)
	}
	if rec := getProfile(f, http.MethodGet, ProfilePathPrefix+"heap", true); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("heap: %d, %d bytes", rec.Code, rec.Body.Len())
	}
	if rec := getProfile(f, http.MethodGet, ProfilePathPrefix+"profile?seconds=1", true); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("cpu profile: %d, %d bytes", rec.Code, rec.Body.Len())
	}
	if rec := getProfile(f, http.MethodGet, ProfilePathPrefix+"nosuch", true); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown profile: %d, want 404", rec.Code)
	}
}

func TestProfilesOffByDefaultAndRefusedWhenDisabled(t *testing.T) {
	f := newFixture(t)
	if rec := getProfile(f, http.MethodGet, ProfilePathPrefix+"heap", true); rec.Code != http.StatusNotFound {
		t.Fatalf("profiles not assembled: %d, want 404", rec.Code)
	}
	cfg := DebugConfig{Token: testGMKey, World: f.world, Telemetry: f.tel, Clock: f.clk, Log: f.srv.cfg.Log,
		SessionIdle: idle, LogRetention: 1000, Disabled: true, Profiles: true}
	if _, err := NewDebugServer(cfg); err == nil {
		t.Fatal("profiles assembled with GM debug disabled, want refused")
	}
}
