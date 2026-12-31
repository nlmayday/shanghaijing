package loot_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Pickup stage latency (总指挥 2026-12-31) on the real executor and a
// temporary schema: one committed pickup records each stage once (one
// drop, one transaction); its replay opens no transaction, so only queue,
// exec and total grow; a refusal in the transaction stops before COMMIT.
func TestPickupRecordsEachStageOncePerTransaction(t *testing.T) {
	t.Parallel()
	rec := &commitpool.StageRecorder{}
	v := newEnv(t, func(d *loot.Deps) { d.Timer = rec })
	v.settle(t, plan(3100, charA))
	counts := func() [7]uint64 {
		s := rec.Snapshot()
		return [7]uint64{s.Queue.Count, s.Begin.Count, s.Lock.Count, s.DB.Count, s.Commit.Count, s.Exec.Count,
			s.Total.Count}
	}
	handed := func(char int64, req string, drop int64) *pb.AssetCommandResult {
		r := pickReq(char, req, drop)
		r.HandedAt = v.clk.Now()
		return v.pick(t, r)
	}
	res := handed(charA, "pt-1", equipDrop(3100))
	wantPick(t, res, equipDrop(3100), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := counts(); got != [7]uint64{1, 1, 1, 1, 1, 1, 1} {
		t.Fatalf("after one pickup (queue begin lock db commit exec total) %v", got)
	}
	handed(charA, "pt-1", equipDrop(3100))
	if got := counts(); got != [7]uint64{2, 1, 1, 1, 1, 2, 2} {
		t.Fatalf("after the replay %v", got)
	}
	// B tries A's protected material drop: refused inside the transaction.
	res = handed(charB, "pt-2", matDrop(3100))
	wantPick(t, res, matDrop(3100), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_LOOT_PROTECTED)
	if got := counts(); got[0] != 3 || got[1] != 2 || got[2] != 2 || got[3] != 2 || got[5] != 3 || got[6] != 3 {
		t.Fatalf("after the refusal %v", got)
	}
}
