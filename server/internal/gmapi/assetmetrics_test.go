package gmapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

type fakeAssetLatency commitpool.Latency

func (f fakeAssetLatency) Latency() commitpool.Latency { return commitpool.Latency(f) }

func getAssets(f *fixture, method, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, AssetMetricsPath, nil)
	if key != "" {
		req.Header.Set(HeaderGMKey, key)
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, req)
	return rec
}

func assetsFixture(t *testing.T, disabled bool) *fixture {
	t.Helper()
	q := commitpool.Histogram{Count: 3, Sum: 90 * time.Millisecond, Max: 60 * time.Millisecond,
		P50: 50 * time.Millisecond, P95: 100 * time.Millisecond, P99: 100 * time.Millisecond}
	q.Hist[0], q.Hist[7], q.Hist[8] = 1, 1, 1
	all := commitpool.StageLatency{Queue: q, Total: commitpool.Histogram{Count: 3}}
	all.Lock.Count, all.DB.Count, all.Commit.Count, all.Begin.Count, all.Exec.Count = 2, 2, 1, 2, 3
	l := commitpool.Latency{All: all, ByOperation: map[pb.AssetOperation]commitpool.StageLatency{
		pb.AssetOperation_ASSET_OPERATION_STACK_SPLIT: {Total: commitpool.Histogram{Count: 1}},
		pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE:   {Total: commitpool.Histogram{Count: 2}},
	}}
	return newFixture(t, func(c *DebugConfig) {
		c.Assets = fakeAssetLatency(l)
		c.Disabled = disabled
	})
}

// GET with the GM key returns the per-stage asset command histograms,
// durations in microseconds, operations sorted by name; readable while
// debug commands are disabled, like the loop metrics.
func TestAssetMetricsReadOnly(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		rec := getAssets(assetsFixture(t, disabled), http.MethodGet, testGMKey)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("disabled=%v: status %d %q %s", disabled, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
		}
		var out assetMetricsReply
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.BucketBoundsUs) != len(commitpool.LatencyBuckets) || out.BucketBoundsUs[0] != 500 ||
			out.BucketBoundsUs[len(out.BucketBoundsUs)-1] != 2_000_000 {
			t.Errorf("bounds %v", out.BucketBoundsUs)
		}
		q := out.Stages.Queue
		if q.Count != 3 || q.SumUs != 90_000 || q.MaxUs != 60_000 || q.P50Us != 50_000 || q.P95Us != 100_000 ||
			q.P99Us != 100_000 || len(q.Hist) != commitpool.LatencyBucketCount || q.Hist[0] != 1 || q.Hist[7] != 1 {
			t.Errorf("queue %+v", q)
		}
		s := out.Stages
		if s.Begin.Count != 2 || s.Lock.Count != 2 || s.DB.Count != 2 || s.Commit.Count != 1 || s.Exec.Count != 3 ||
			s.Total.Count != 3 {
			t.Errorf("stages %+v", s)
		}
		if len(out.Operations) != 2 || out.Operations[0].Operation != "ITEM_MOVE" ||
			out.Operations[1].Operation != "STACK_SPLIT" || out.Operations[0].Stages.Total.Count != 2 {
			t.Errorf("operations %+v", out.Operations)
		}
	}
	// The raw JSON keys the README documents.
	var raw map[string]map[string]map[string]json.RawMessage
	rec := getAssets(assetsFixture(t, false), http.MethodGet, testGMKey)
	var top map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &top); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"bucket_bounds_us", "stages", "operations"} {
		if _, ok := top[k]; !ok {
			t.Errorf("missing key %q in %s", k, rec.Body.String())
		}
	}
	if err := json.Unmarshal([]byte(`{"x":`+string(top["stages"])+`}`), &raw); err != nil {
		t.Fatal(err)
	}
	for _, st := range []string{"queue", "begin", "lock", "db", "commit", "exec", "total"} {
		for _, k := range []string{"count", "sum_us", "max_us", "p50_us", "p95_us", "p99_us", "hist"} {
			if _, ok := raw["x"][st][k]; !ok {
				t.Errorf("stage %q lacks %q", st, k)
			}
		}
	}
}

// Without the key 401; other methods 405; no source 404.
func TestAssetMetricsGuarded(t *testing.T) {
	f := assetsFixture(t, false)
	if rec := getAssets(f, http.MethodGet, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("no key: %d", rec.Code)
	}
	if rec := getAssets(f, http.MethodGet, "wrong-key-wrong-key-wrong-key-00"); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong key: %d", rec.Code)
	}
	if rec := getAssets(f, http.MethodPost, testGMKey); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
	if rec := getAssets(newFixture(t), http.MethodGet, testGMKey); rec.Code != http.StatusNotFound {
		t.Errorf("no source: %d", rec.Code)
	}
}
