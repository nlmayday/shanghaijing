package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// P2-B17: the player Register interface refuses bot_ names, so shj-bot must
// never call it to build accounts. provision goes through the GM interface
// only, and without a GM key it stops with a clear error instead of falling
// back to registration.
func TestProvisionWithoutGMKeyFailsAndNeverRegisters(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "unexpected", http.StatusInternalServerError)
	}))
	defer srv.Close()
	env := map[string]string{} // no SHJ_GM_KEY
	var out, errOut bytes.Buffer
	code := cmdProvision([]string{
		"-base", srv.URL,
		"-accounts", filepath.Join(t.TempDir(), "accounts.json"),
		"-data", filepath.Join("..", "..", "..", "data"),
		"-gm-url", srv.URL,
		"-n", "1",
	}, &out, &errOut, func(k string) string { return env[k] })
	if code == 0 {
		t.Fatalf("exit code 0 without a GM key; stderr %q", errOut.String())
	}
	if !strings.Contains(errOut.String(), "SHJ_GM_KEY") {
		t.Errorf("error does not name SHJ_GM_KEY: %q", errOut.String())
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requests reached the server without a GM key (registration fallback)", n)
	}
}

// The full script no longer registers: the account must already exist (made
// through the GM interface), so no Register call is made.
func TestFullScriptDoesNotRegister(t *testing.T) {
	var registers atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/Register") {
			registers.Add(1)
		}
		http.Error(w, "stop", http.StatusInternalServerError)
	}))
	defer srv.Close()
	s := newSession(sessionConfig{base: srv.URL, build: "t"}, poolAccount{Name: "bot_t_0", Password: "x"}, newStats())
	_, _ = fullScript(t.Context(), nil, s)
	if n := registers.Load(); n != 0 {
		t.Errorf("fullScript called Register %d times", n)
	}
}
