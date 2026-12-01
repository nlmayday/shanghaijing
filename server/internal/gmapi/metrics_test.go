package gmapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

type fakeLoops map[port.MapID]zone.Metrics

func (f fakeLoops) LoopMetrics() map[port.MapID]zone.Metrics { return f }

func getLoops(f *fixture, method, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, LoopMetricsPath, nil)
	if key != "" {
		req.Header.Set(HeaderGMKey, key)
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, req)
	return rec
}

func loopsFixture(t *testing.T, disabled bool) *fixture {
	t.Helper()
	m := zone.Metrics{Ticks: 1200, LastTick: 250 * time.Microsecond, MaxTick: 3 * time.Millisecond, QueueLen: 2, QueueCap: 1024,
		Overruns: 1, Lag: 0, Rejected: 3, P50: 250 * time.Microsecond, P95: time.Millisecond, P99: 2 * time.Millisecond,
		LastAt: 1_764_590_400_000, Players: 2, Monsters: 31}
	m.TickHist[2] = 1200
	return newFixture(t, func(c *DebugConfig) {
		c.Loops = fakeLoops{"w01": m, "test_s05_square": {}}
		c.Disabled = disabled
	})
}

// GET with the GM key returns every map's loop metrics, durations in
// microseconds, maps sorted by id; the endpoint stays readable in formal
// builds where debug commands are disabled.
func TestLoopMetricsReadOnly(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		rec := getLoops(loopsFixture(t, disabled), http.MethodGet, testGMKey)
		if rec.Code != http.StatusOK {
			t.Fatalf("disabled=%v: status %d %s", disabled, rec.Code, rec.Body.String())
		}
		var out loopMetricsReply
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Maps) != 2 || out.Maps[0].MapID != "test_s05_square" || out.Maps[1].MapID != "w01" {
			t.Fatalf("maps %+v", out.Maps)
		}
		w := out.Maps[1]
		if w.Players != 2 || w.Monsters != 31 || w.Ticks != 1200 || w.LastTickUs != 250 || w.MaxTickUs != 3000 ||
			w.P50Us != 250 || w.P95Us != 1000 || w.P99Us != 2000 || w.QueueLen != 2 || w.QueueCap != 1024 ||
			w.Overruns != 1 || w.Rejected != 3 || w.LastAtUnixMs != 1_764_590_400_000 || w.TickHist[2] != 1200 {
			t.Errorf("w01 %+v", w)
		}
		if len(out.TickBucketsUs) != len(zone.TickBuckets) || out.TickBucketsUs[0] != 100 {
			t.Errorf("buckets %v", out.TickBucketsUs)
		}
	}
}

// Without the key 401; other methods 405; no metrics source 404.
func TestLoopMetricsGuarded(t *testing.T) {
	f := loopsFixture(t, false)
	if rec := getLoops(f, http.MethodGet, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("no key: %d", rec.Code)
	}
	if rec := getLoops(f, http.MethodGet, "wrong-key-wrong-key-wrong-key-00"); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong key: %d", rec.Code)
	}
	if rec := getLoops(f, http.MethodPost, testGMKey); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
	if rec := getLoops(newFixture(t), http.MethodGet, testGMKey); rec.Code != http.StatusNotFound {
		t.Errorf("no source: %d", rec.Code)
	}
}
