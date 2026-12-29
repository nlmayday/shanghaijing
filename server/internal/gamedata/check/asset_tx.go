package check

import "fmt"

const (
	assetTxSet          = "ASSET-TX-V1"
	assetTxCommitKey    = "asset_tx.commit_timeout_ms"
	assetTxRetainKey    = "asset_tx.result_retain_ms"
	assetTxAttemptsKey  = "asset_tx.unknown_query_attempts_count"
	assetTxBackoffKey   = "asset_tx.unknown_query_backoff_ms"
	assetTxLoopKey      = "asset_tx.loop_outcome_timeout_ms"
	assetTxRunKey       = "asset_tx.handoff_run_timeout_ms"
	assetTxFile         = "account/params/" + assetTxSet + ".yaml"
	assetTxResolveLabel = assetTxCommitKey + " + " + assetTxAttemptsKey + " × " + assetTxBackoffKey
)

// checkAssetTx is CFG-X-ASSET-TX (P2-B04, DEC-2026-168①, ISS-245):
//   - a stored result outlives the transaction that wrote it:
//     asset_tx.result_retain_ms > asset_tx.commit_timeout_ms;
//   - a commit whose outcome was lost is resolved by the server (commit
//     timeout plus the unknown-result query retries) before the client
//     marks the request unknown: below WORLD-NET-V1 net.request_timeout_ms;
//   - a map loop does not hand out again work whose sends may still be
//     running (ISS-394): asset_tx.loop_outcome_timeout_ms above
//     (attempts + 1) × commit timeout + attempts × backoff;
//   - a handoff run's deadline (ISS-395 补充) leaves room for the wait for
//     asset commands in flight, one position transaction's worst case and
//     the join: asset_tx.handoff_run_timeout_ms above 2 × commit timeout +
//     (attempts + 1) × commit timeout + attempts × backoff.
//
// Missing keys are the parameter-set Schema's finding, not this check's.
func checkAssetTx(c *Context) []Finding {
	ps, ok := c.Snap.ParamSet(assetTxSet)
	if !ok || ps.Status == "deprecated" || ps.Status == "disabled" {
		return nil
	}
	commit, okC := paramInt(ps, assetTxCommitKey)
	retain, okR := paramInt(ps, assetTxRetainKey)
	var out []Finding
	if okC && okR && retain <= commit {
		out = append(out, assetTxFinding(assetTxRetainKey,
			fmt.Sprintf("%s must be above %s: %d <= %d", assetTxRetainKey, assetTxCommitKey, retain, commit)))
	}
	attempts, okA := paramInt(ps, assetTxAttemptsKey)
	backoff, okB := paramInt(ps, assetTxBackoffKey)
	if loop, okL := paramInt(ps, assetTxLoopKey); okC && okA && okB && okL {
		if worst := (attempts+1)*commit + attempts*backoff; loop <= worst {
			out = append(out, assetTxFinding(assetTxLoopKey,
				fmt.Sprintf("%s = %d ms must be above a send's worst case (%s + 1) × %s + %s × %s = %d ms", assetTxLoopKey,
					loop, assetTxAttemptsKey, assetTxCommitKey, assetTxAttemptsKey, assetTxBackoffKey, worst)))
		}
	}
	if run, okH := paramInt(ps, assetTxRunKey); okC && okA && okB && okH {
		if floor := 2*commit + (attempts+1)*commit + attempts*backoff; run <= floor {
			out = append(out, assetTxFinding(assetTxRunKey,
				fmt.Sprintf("%s = %d ms must be above the asset wait, a send's worst case and the join, 2 × %s + (%s + 1) × %s + %s × %s = %d ms",
					assetTxRunKey, run, assetTxCommitKey, assetTxAttemptsKey, assetTxCommitKey, assetTxAttemptsKey, assetTxBackoffKey, floor)))
		}
	}
	net, okN := c.Snap.ParamSet(worldNetSet)
	if !okC || !okA || !okB || !okN {
		return out
	}
	request, okQ := paramInt(net, requestTimeoutKey)
	if resolve := commit + attempts*backoff; okQ && resolve >= request {
		out = append(out, assetTxFinding(assetTxCommitKey,
			fmt.Sprintf("%s = %d ms must be below WORLD-NET-V1 %s = %d ms", assetTxResolveLabel, resolve, requestTimeoutKey, request)))
	}
	return out
}

func assetTxFinding(key, msg string) Finding {
	return Finding{Check: ExtraAssetTx, File: assetTxFile, Row: assetTxSet, Path: "/params/" + key, Blocking: true, Message: msg}
}
