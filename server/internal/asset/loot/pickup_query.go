package loot

import (
	"cmp"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// mergePickups is PICKUP's tx.Handler.MergeSubKeys (ISS-409, 总指挥裁定
// 2026-12-31): the answer to a result query by request_id alone, built
// from the per-drop results stored under it, like the map loop's answer
// (lootplan.PickupOverall, MergePickupResult).
//
//   - Every drop of the request has a pickups entry, in the frame's
//     drop_ids order (recorded with each stored result, tx.Command
//     .SubKeyOrder). Results stored before the order was recorded come
//     in commit-time order, then by drop ID; a stored drop the recorded
//     order lacks follows the listed ones.
//   - A drop with no stored result (refused by the map loop's precheck,
//     or never handed to the kernel) is "not processed": FAILED_RETRYABLE
//     with ASSET_REQUEST_UNKNOWN — the kernel never received it and
//     nothing changed (asset.proto, errors.proto). It is never left out.
//
// A drop still in flight never gets here: the executor answers
// IN_PROGRESS for the whole request first. The stored results are not
// changed.
func mergePickups(requestID string, subs []tx.SubResult) *pb.AssetCommandResult {
	byDrop := make(map[string]*pb.AssetCommandResult, len(subs))
	for _, s := range subs {
		byDrop[s.SubKey] = s.Result
	}
	out := &pb.AssetCommandResult{RequestId: requestID, Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP}
	order := pickupOrder(subs)
	for _, drop := range order {
		r, ok := byDrop[drop]
		if !ok {
			out.Pickups = append(out.Pickups, &pb.PickupItemResult{DropId: drop,
				Result: pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE, ErrorCode: pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN})
			continue
		}
		out.Pickups = append(out.Pickups, &pb.PickupItemResult{DropId: drop, Result: r.GetResult(), ErrorCode: r.GetErrorCode()})
	}
	out.Result, out.ErrorCode = lootplan.PickupOverall(out.Pickups, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	for _, drop := range order {
		if r, ok := byDrop[drop]; ok {
			lootplan.MergePickupResult(out, r)
		}
	}
	// Every entry is final (UNKNOWN is never stored): the merged result
	// ends the request's pending mark (P2-S07c).
	if out.Views == nil {
		out.Views = &pb.AssetViewSync{}
	}
	if !slices.Contains(out.Views.PendingCleared, requestID) {
		out.Views.PendingCleared = append(out.Views.PendingCleared, requestID)
	}
	return out
}

// pickupOrder is the request's drop order: the order recorded with the
// earliest committed result, then every stored drop it does not list, by
// commit time and drop ID.
func pickupOrder(subs []tx.SubResult) []string {
	sorted := slices.Clone(subs)
	slices.SortStableFunc(sorted, func(a, b tx.SubResult) int {
		return cmp.Or(a.CommittedAt.Compare(b.CommittedAt), cmp.Compare(a.SubKey, b.SubKey))
	})
	var order []string
	seen := map[string]bool{}
	add := func(drop string) {
		if !seen[drop] {
			seen[drop] = true
			order = append(order, drop)
		}
	}
	for _, s := range sorted {
		if ps := s.Result.GetPickups(); len(ps) > 0 {
			for _, p := range ps {
				add(p.GetDropId())
			}
			break
		}
	}
	for _, s := range sorted {
		add(s.SubKey)
	}
	return order
}
