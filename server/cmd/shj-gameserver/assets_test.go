package main

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type stubExec struct{ got chan tx.Command }

func (s stubExec) Execute(_ context.Context, c tx.Command) tx.Reply {
	s.got <- c
	return tx.Reply{Result: &pb.AssetCommandResult{RequestId: c.RequestID, Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}
}

func (stubExec) Query(context.Context, tx.Key) *pb.AssetResultQueryReply {
	return &pb.AssetResultQueryReply{}
}

type stubAccounts struct{}

func (stubAccounts) AccountOf(context.Context, int64) (int64, error) { return 7, nil }

type stubViews struct{}

func (stubViews) ReadView(context.Context, int64, int64, []pb.AssetViewKind) (*pb.AssetViewSync, error) {
	return &pb.AssetViewSync{Full: true}, nil
}

// P2-B04: the world's asset kernel port runs on the commit pool; a full
// queue is the world's WORLD_BUSY.
func TestWorldAssetPortRunsOnTheCommitPool(t *testing.T) {
	ex := stubExec{got: make(chan tx.Command, 1)}
	pool, err := commitpool.New(commitpool.Config{Workers: 1, QueueCap: 1, UnknownAttempts: 0, UnknownBackoff: time.Millisecond},
		commitpool.Deps{Executor: ex, Accounts: stubAccounts{}, Views: stubViews{}, Scopes: tx.NewRegistry(),
			Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))})
	if err != nil {
		t.Fatal(err)
	}
	var k port.AssetKernel = worldAssets{pool: pool}
	req := port.AssetRequest{Character: 11, RequestID: "r-1", Tick: 3, Reserved: map[string]int64{"spirit_stone": 4},
		NPC: "npc_qh_smith", Command: &pb.AssetCommand{RequestId: "r-1", Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, TargetIds: []string{"1"}}}
	got := make(chan port.AssetReply, 1)
	if err := k.SubmitAsset(req, func(r port.AssetReply) { got <- r }); err != nil {
		t.Fatal(err)
	}
	if err := k.LoadAssetView(port.AssetRequest{Character: 11, View: &pb.AssetViewRequest{}}, func(port.AssetReply) {}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Fatalf("full queue: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go pool.Run(ctx)
	c := <-ex.got
	if c.Actor != 11 || c.Account != 7 || c.Tick != 3 || c.Reserved["spirit_stone"] != 4 || c.NPC != "npc_qh_smith" {
		t.Errorf("command %+v", c)
	}
	if r := <-got; r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Errorf("reply %+v", r)
	}
}
