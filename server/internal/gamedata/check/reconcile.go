package check

import "fmt"

const (
	reconcileSet      = "RECONCILE-V1"
	reconcileGraceKey = "reconcile.expiry_grace_ms"
	reconcileFile     = "account/params/" + reconcileSet + ".yaml"
	assetTxCleanupKey = "asset_tx.cleanup_interval_ms"
)

// checkReconcile is CFG-X-RECONCILE (ISS-396③, 总指挥 2026-12-30): the asset
// reconciliation's expiry grace is its own key. Where the asset kernel is
// configured (ASSET-TX-V1) RECONCILE-V1 must be there too, since the
// reconciliation refuses to run without it; and the grace may not be
// shorter than the buyback sweep's interval (asset_tx.cleanup_interval_ms),
// or every entry expiring between two sweeps would be reported. A missing
// key inside the set is the Schema's finding.
func checkReconcile(c *Context) []Finding {
	asset, ok := c.Snap.ParamSet(assetTxSet)
	if !ok || asset.Status == "deprecated" || asset.Status == "disabled" {
		return nil
	}
	rec, ok := c.Snap.ParamSet(reconcileSet)
	if !ok || rec.Status == "deprecated" || rec.Status == "disabled" {
		return []Finding{reconcileFinding("/", fmt.Sprintf("%s with %s is required where %s is configured (ISS-396③)",
			reconcileSet, reconcileGraceKey, assetTxSet))}
	}
	grace, okG := paramInt(rec, reconcileGraceKey)
	cleanup, okC := paramInt(asset, assetTxCleanupKey)
	if okG && okC && grace < cleanup {
		return []Finding{reconcileFinding("/params/"+reconcileGraceKey, fmt.Sprintf(
			"%s = %d ms must not be shorter than ASSET-TX-V1 %s = %d ms (the buyback sweep's interval)",
			reconcileGraceKey, grace, assetTxCleanupKey, cleanup))}
	}
	return nil
}

func reconcileFinding(path, msg string) Finding {
	return Finding{Check: ExtraReconcile, File: reconcileFile, Row: reconcileSet, Path: path, Blocking: true, Message: msg}
}
