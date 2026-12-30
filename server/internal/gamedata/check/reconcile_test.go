package check

import "testing"

// CFG-X-RECONCILE (ISS-396③): the asset reconciliation's expiry grace is its
// own required key, RECONCILE-V1 reconcile.expiry_grace_ms. Where the asset
// kernel is configured (ASSET-TX-V1) the set must be there, and the grace
// may not be shorter than the buyback sweep's interval
// (asset_tx.cleanup_interval_ms), or every expiry between two sweeps would
// be reported.

func reconcileFixture(t *testing.T, graceMs int64) *fixture {
	f := assetTxFixture(t, assetTxGood) // asset_tx.cleanup_interval_ms 600000
	f.paramSet("account", "RECONCILE-V1", map[string]any{"reconcile.expiry_grace_ms": p("_ms", graceMs)})
	return f
}

func TestReconcileGracePasses(t *testing.T) {
	for _, ms := range []int64{600000, 900000} {
		mustPass(t, reconcileFixture(t, ms).run(ExtraReconcile))
	}
}

func TestReconcileGraceShorterThanSweepRejected(t *testing.T) {
	f := reconcileFixture(t, 599999)
	mustFail(t, f.run(ExtraReconcile), ExtraReconcile, "reconcile.expiry_grace_ms", "asset_tx.cleanup_interval_ms")
	if rep := f.report(); !rep.Blocking() {
		t.Error("full registry did not block")
	}
}

func TestReconcileSetMissingRejected(t *testing.T) {
	f := assetTxFixture(t, assetTxGood)
	mustFail(t, f.run(ExtraReconcile), ExtraReconcile, "RECONCILE-V1", "reconcile.expiry_grace_ms")
}

func TestReconcileWithoutAssetKernelPasses(t *testing.T) {
	mustPass(t, newFixture(t).run(ExtraReconcile))
}
