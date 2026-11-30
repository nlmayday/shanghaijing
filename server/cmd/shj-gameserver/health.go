package main

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
)

// loopState is a map loop's state as /healthz reports it.
type loopState string

const (
	loopRunning loopState = "running"
	loopStopped loopState = "stopped"
)

// mapState is one map loop in /healthz.
type mapState struct {
	MapID string    `json:"map_id"`
	State loopState `json:"state"`
}

// health serves GET /healthz: 200 "ok" while serving, 503 "maintenance"
// while draining and 503 "degraded" when a map loop stopped. It returns the
// build, the configuration hash and the map loop states only: no host
// name, addresses, dependency details or stack traces (DEC-2026-117).
type health struct {
	build, configHash string
	maps              func() []mapState
	draining          atomic.Bool
}

type healthBody struct {
	Status     string     `json:"status"`
	Build      string     `json:"build"`
	ConfigHash string     `json:"config_hash"`
	Maps       []mapState `json:"maps"`
}

func newHealth(build, configHash string, maps func() []mapState) *health {
	return &health{build: build, configHash: configHash, maps: maps}
}

// setDraining switches /healthz to 503 maintenance for the rest of the
// process lifetime (shutdown started).
func (h *health) setDraining() { h.draining.Store(true) }

func (h *health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body := healthBody{Status: "ok", Build: h.build, ConfigHash: h.configHash, Maps: h.maps()}
	code := http.StatusOK
	for _, m := range body.Maps {
		if m.State != loopRunning {
			body.Status, code = "degraded", http.StatusServiceUnavailable
		}
	}
	if h.draining.Load() {
		body.Status, code = "maintenance", http.StatusServiceUnavailable
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
