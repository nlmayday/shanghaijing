package assets

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-A13: a pickup the loop runs itself holds a pending mark like a kernel
// command; its terminal result clears the mark (pending_cleared), an
// UNKNOWN one keeps it; nothing goes to the kernel.
func TestLoopRunCommandMarks(t *testing.T) {
	f := newFx(t)
	ac := &pb.AssetCommand{RequestId: "p-1", Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP, TargetIds: []string{"77"}}
	if !f.g.Begin(3, charA, connA, ac, 1000) {
		t.Fatal("fresh pickup refused")
	}
	if f.g.PendingCount(charA) != 1 || len(f.d.take(connA)) != 1 {
		t.Fatal("no pending mark")
	}
	if f.g.Begin(4, charA, connA, ac, 1000) || f.g.PendingCount(charA) != 1 {
		t.Fatal("resend marked twice")
	}
	f.d.take(connA)
	f.g.Finish(5, charA, &pb.AssetCommandResult{RequestId: "p-1", Result: pb.AssetResult_ASSET_RESULT_UNKNOWN})
	if f.g.PendingCount(charA) != 1 {
		t.Fatal("UNKNOWN cleared the mark")
	}
	f.d.take(connA)
	f.g.Finish(6, charA, &pb.AssetCommandResult{RequestId: "p-1", Result: ok})
	got := f.d.take(connA)
	if f.g.PendingCount(charA) != 0 || len(got) != 1 ||
		!slices.Contains(got[0].GetAssetCommandResult().GetViews().GetPendingCleared(), "p-1") {
		t.Fatalf("terminal result: pending %d, frames %v", f.g.PendingCount(charA), got)
	}
	if len(f.k.subs) != 0 {
		t.Fatal("a loop-run command reached the kernel")
	}
}
