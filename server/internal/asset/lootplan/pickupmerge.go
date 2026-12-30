package lootplan

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Merging the per-drop results of one PickupRequest frame into the one
// AssetCommandResult the player gets (DEC-2026-160②). The map loop's
// answer (world/scene) and the kernel's answer to a result query by
// request_id (asset/loot, ISS-409) use the same rules.

// PickupOverall is the result of the whole request (asset.proto pickups):
// any SUCCESS is SUCCESS, else any UNKNOWN is UNKNOWN, else the first
// failure; no item at all is REJECTED with the request-wide code all.
func PickupOverall(items []*pb.PickupItemResult, all pb.ErrorCode) (pb.AssetResult, pb.ErrorCode) {
	if len(items) == 0 {
		return pb.AssetResult_ASSET_RESULT_REJECTED, all
	}
	for _, want := range []pb.AssetResult{pb.AssetResult_ASSET_RESULT_SUCCESS, pb.AssetResult_ASSET_RESULT_UNKNOWN} {
		if slices.ContainsFunc(items, func(it *pb.PickupItemResult) bool { return it.GetResult() == want }) {
			return want, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
		}
	}
	return items[0].GetResult(), items[0].GetErrorCode()
}

// MergePickupResult folds one drop's kernel result into the request's
// result: grants add up, views merge (later container and item states
// replace earlier ones), the last commit time and the first root event
// stay. r is not changed; out shares its grant and view messages.
func MergePickupResult(out, r *pb.AssetCommandResult) {
	out.Grants = append(out.Grants, r.GetGrants()...)
	out.CommittedAtUnixMs = max(out.CommittedAtUnixMs, r.GetCommittedAtUnixMs())
	if out.RootEventId == "" {
		out.RootEventId = r.GetRootEventId()
	}
	if v := r.GetViews(); v != nil {
		if out.Views == nil {
			out.Views = &pb.AssetViewSync{}
		}
		mergeViews(out.Views, v)
	}
}

func mergeViews(dst, src *pb.AssetViewSync) {
	for _, c := range src.GetContainers() {
		dst.Containers = slices.DeleteFunc(dst.Containers, func(x *pb.ContainerView) bool { return x.GetKind() == c.GetKind() })
		dst.Containers = append(dst.Containers, c)
	}
	for _, it := range src.GetItems() {
		dst.Items = slices.DeleteFunc(dst.Items, func(x *pb.ItemInstanceView) bool { return x.GetInstanceId() == it.GetInstanceId() })
		dst.Items = append(dst.Items, it)
	}
	for _, st := range src.GetStacks() {
		dst.Stacks = slices.DeleteFunc(dst.Stacks, func(x *pb.StackView) bool { return x.GetStackId() == st.GetStackId() })
		dst.Stacks = append(dst.Stacks, st)
	}
	dst.RemovedItemIds = appendNew(dst.RemovedItemIds, src.GetRemovedItemIds())
	dst.PendingCleared = appendNew(dst.PendingCleared, src.GetPendingCleared())
	for _, k := range src.GetKindsIncluded() {
		if !slices.Contains(dst.KindsIncluded, k) {
			dst.KindsIncluded = append(dst.KindsIncluded, k)
		}
	}
	if src.GetConfigHash() != "" {
		dst.ConfigHash = src.GetConfigHash()
	}
}

func appendNew(dst, src []string) []string {
	for _, id := range src {
		if !slices.Contains(dst, id) {
			dst = append(dst, id)
		}
	}
	return dst
}
