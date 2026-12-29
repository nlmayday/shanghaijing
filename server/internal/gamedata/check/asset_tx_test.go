package check

import "testing"

// CFG-X-ASSET-TX (P2-B04, DEC-2026-168①, ISS-245): the asset transaction
// parameters agree with each other and with the client's request timeout.

type assetTxValues struct {
	commitMs, retainMs, attempts, backoffMs, requestMs, loopMs, runMs int64
}

func assetTxFixture(t *testing.T, v assetTxValues) *fixture {
	f := netFixture(t, v.requestMs, 15000)
	f.paramSet("account", "ASSET-TX-V1", map[string]any{
		"asset_tx.commit_timeout_ms":            p("_ms", v.commitMs),
		"asset_tx.result_retain_ms":             p("_ms", v.retainMs),
		"asset_tx.commit_workers_count":         p("_count", int64(8)),
		"asset_tx.commit_queue_count":           p("_count", int64(1024)),
		"asset_tx.unknown_query_attempts_count": p("_count", v.attempts),
		"asset_tx.unknown_query_backoff_ms":     p("_ms", v.backoffMs),
		"asset_tx.cleanup_interval_ms":          p("_ms", int64(600000)),
		"asset_tx.cleanup_batch_count":          p("_count", int64(1000)),
		"asset_tx.loop_outcome_timeout_ms":      p("_ms", v.loopMs),
		"asset_tx.handoff_run_timeout_ms":       p("_ms", v.runMs),
	})
	return f
}

var assetTxGood = assetTxValues{commitMs: 5000, retainMs: 604800000, attempts: 3, backoffMs: 500, requestMs: 10000, loopMs: 30000, runMs: 45000}

func TestAssetTxParametersPass(t *testing.T) {
	mustPass(t, assetTxFixture(t, assetTxGood).run(ExtraAssetTx))
}

func TestAssetTxParametersRejected(t *testing.T) {
	cases := map[string]struct {
		v    assetTxValues
		want string
	}{
		"retention not above the commit timeout": {assetTxValues{5000, 5000, 3, 500, 10000, 30000, 45000}, "asset_tx.result_retain_ms"},
		"unknown not resolved before the client gives up": {assetTxValues{5000, 604800000, 10, 600, 10000, 60000, 80000},
			"net.request_timeout_ms"},
		"commit timeout beyond the request timeout": {assetTxValues{12000, 604800000, 0, 500, 10000, 30000, 45000}, "net.request_timeout_ms"},
		// ISS-394: (3+1) × 5000 + 3 × 500 = 21500 ms
		"loop outcome wait within a send's worst case": {assetTxValues{5000, 604800000, 3, 500, 10000, 21500, 45000},
			"asset_tx.loop_outcome_timeout_ms"},
		// ISS-395 补充: 2 × 5000 + (3+1) × 5000 + 3 × 500 = 31500 ms
		"handoff run within the asset wait, a send's worst case and the join": {
			assetTxValues{5000, 604800000, 3, 500, 10000, 30000, 31500}, "asset_tx.handoff_run_timeout_ms"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := assetTxFixture(t, c.v)
			mustFail(t, f.run(ExtraAssetTx), ExtraAssetTx, c.want)
			if rep := f.report(); !rep.Blocking() {
				t.Error("full registry did not block")
			}
		})
	}
}

func TestAssetTxNoSetPasses(t *testing.T) {
	mustPass(t, newFixture(t).run(ExtraAssetTx))
}
