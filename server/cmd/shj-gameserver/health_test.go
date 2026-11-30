package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func getHealth(t *testing.T, h http.Handler, method string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, "/healthz", nil))
	var body map[string]any
	if rec.Code != http.StatusMethodNotAllowed {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("body %q: %v", rec.Body.String(), err)
		}
	}
	return rec, body
}

// GET /healthz: 200 with the build, the configuration hash and each map
// loop's state while serving, 503 "maintenance" while draining; never the
// host name, addresses, dependency details or stack traces (DEC-2026-117).
func TestP1D11HealthzContract(t *testing.T) {
	h := newHealth("abc123def456", "cfghash", func() []mapState {
		return []mapState{{MapID: "w01", State: loopRunning}}
	})
	rec, body := getHealth(t, h, http.MethodGet)
	if rec.Code != http.StatusOK || body["status"] != "ok" || body["build"] != "abc123def456" || body["config_hash"] != "cfghash" {
		t.Fatalf("serving: %d %v", rec.Code, body)
	}
	maps, _ := body["maps"].([]any)
	if len(maps) != 1 {
		t.Fatalf("maps %v", body["maps"])
	}
	if m, _ := maps[0].(map[string]any); m["map_id"] != "w01" || m["state"] != "running" {
		t.Errorf("map state %v", maps[0])
	}
	allowed := map[string]bool{"status": true, "build": true, "config_hash": true, "maps": true}
	for k := range body {
		if !allowed[k] {
			t.Errorf("unexpected field %q", k)
		}
	}
	if host, err := os.Hostname(); err == nil && host != "" && strings.Contains(rec.Body.String(), host) {
		t.Errorf("host name in %s", rec.Body.String())
	}
	if ct := rec.Header().Get("Cache-Control"); ct != "no-store" {
		t.Errorf("cache control %q", ct)
	}

	h.setDraining()
	rec, body = getHealth(t, h, http.MethodGet)
	if rec.Code != http.StatusServiceUnavailable || body["status"] != "maintenance" {
		t.Errorf("draining: %d %v", rec.Code, body)
	}
	if rec, _ := getHealth(t, h, http.MethodPost); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
}

// A stopped map loop makes the process unhealthy.
func TestP1D11HealthzStoppedLoop(t *testing.T) {
	h := newHealth("b", "c", func() []mapState { return []mapState{{MapID: "w01", State: loopStopped}} })
	if rec, body := getHealth(t, h, http.MethodGet); rec.Code != http.StatusServiceUnavailable || body["status"] != "degraded" {
		t.Errorf("stopped loop: %d %v", rec.Code, body)
	}
}
