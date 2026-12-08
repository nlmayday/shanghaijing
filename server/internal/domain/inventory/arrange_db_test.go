package inventory_test

import (
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

const (
	kBag   = pb.ContainerKind_CONTAINER_KIND_BAG
	ok     = pb.AssetResult_ASSET_RESULT_SUCCESS
	reject = pb.AssetResult_ASSET_RESULT_REJECTED
	none   = pb.ErrorCode_ERROR_CODE_UNSPECIFIED
)

// P2-B05 移动到指定格、交换两格：成功后视图给出新格位，账本各一条 MOVED；同一 request_id 重放
// 返回原结果不再执行；越界格被拒且什么都不变。
func TestItemMoveAndSwap(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	v.stack(t, 1002, bag, "BAG", 1, "mat_b", 3)

	rep := v.run(t, move("m1", 1001, kBag, 5))
	wantResult(t, rep, ok, none)
	if s, found := slotOf(rep.Result, kBag, 1001); !found || s != 5 || v.slot(t, 1001) != 5 {
		t.Fatalf("after move: view slot %d (%v), stored %d, want 5", s, found, v.slot(t, 1001))
	}
	again := v.run(t, move("m1", 1001, kBag, 5))
	if !again.Replayed || again.Result.GetCommittedAtUnixMs() != rep.Result.GetCommittedAtUnixMs() {
		t.Errorf("replay: replayed %v", again.Replayed)
	}

	wantResult(t, v.run(t, move("m2", 1002, kBag, 5, 1001)), ok, none) // swap with 1001
	if v.slot(t, 1002) != 5 || v.slot(t, 1001) != 1 {
		t.Errorf("after swap: 1002 at %d, 1001 at %d; want 5 and 1", v.slot(t, 1002), v.slot(t, 1001))
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE event_type = 'MOVED' AND request_id = 'm2'`); n != 2 {
		t.Errorf("swap ledger rows %d, want 2", n)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE request_id = 'm1'`); n != 1 {
		t.Errorf("move ledger rows %d after replay, want 1", n)
	}

	ver := v.version(t, 1001)
	wantResult(t, v.run(t, move("m3", 1001, kBag, 10)), reject, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	if v.slot(t, 1001) != 1 || v.version(t, 1001) != ver {
		t.Error("refused move changed the item")
	}
	// Cross-container moves go through the warehouse and equip commands.
	wantResult(t, v.run(t, move("m4", 1001, pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, 0)), reject,
		pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
}

// 并发冲突：两条命令带同一期望版本抢同一实例，只有一条成功，另一条 ASSET_STALE_VERSION。
func TestItemMoveConcurrentStaleVersion(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	exp := []*pb.ExpectedVersion{{TargetId: "1001", Version: 0}}
	var wg sync.WaitGroup
	reps := make([]tx.Reply, 2)
	for i, slot := range []uint32{6, 7} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := move("c"+string(rune('a'+i)), 1001, kBag, slot)
			c.ExpectedVersions = exp
			reps[i] = v.run(t, c)
		}()
	}
	wg.Wait()
	won, stale := 0, 0
	for _, r := range reps {
		switch {
		case r.Result.GetResult() == ok:
			won++
		case r.Result.GetErrorCode() == pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION:
			stale++
		}
	}
	if won != 1 || stale != 1 {
		t.Errorf("won %d stale %d, want 1 and 1", won, stale)
	}
}

// 事务中途失败：提交前注入故障，实例、容器、账本都不变，结果可重试。
func TestArrangeFaultLeavesNothing(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	v.stack(t, 1002, bag, "BAG", 3, "mat_b", 5)
	cver := v.int(t, `SELECT version FROM containers WHERE container_id = $1`, bag)
	v.failAt = true
	for _, c := range []*pb.AssetCommand{move("f1", 1001, kBag, 4), split("f2", 1001, 2, 6), sortCmd("f3", kBag)} {
		wantResult(t, v.run(t, c), pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE, pb.ErrorCode_ERROR_CODE_INTERNAL)
	}
	if v.slot(t, 1001) != 0 || v.version(t, 1001) != 0 || v.int(t, `SELECT count(*) FROM items`) != 2 ||
		v.int(t, `SELECT count(*) FROM item_events`) != 0 ||
		v.int(t, `SELECT version FROM containers WHERE container_id = $1`, bag) != cver {
		t.Error("failed commits left changes")
	}
}

// 拆分：数量 1 到当前数量减 1；拆出的堆叠保留模板、绑定与来源，总量守恒；重放不再拆；
// 数量越界、目标格被占、背包满各自被拒且源不变。
func TestStackSplit(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	v.stack(t, 1002, bag, "BAG", 1, "mat_b", 5)
	rep := v.run(t, split("s1", 1001, 2, 4))
	wantResult(t, rep, ok, none)
	again := v.run(t, split("s1", 1001, 2, 4))
	if !again.Replayed {
		t.Error("split replay executed again")
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = 'mat_a'`); n != 2 {
		t.Fatalf("mat_a stacks %d, want 2", n)
	}
	if v.int(t, `SELECT sum(amount) FROM items WHERE template_id = 'mat_a'`) != 5 ||
		v.int(t, `SELECT amount FROM items WHERE item_id = 1001`) != 3 ||
		v.int(t, `SELECT amount FROM items WHERE container_id = $1 AND slot = 4 AND binding = 'UNBOUND'
			AND source_class = 'NATURAL'`, bag) != 2 {
		t.Error("split amounts or inherited fields wrong")
	}
	if _, found := slotOf(rep.Result, kBag, 1001); !found {
		t.Error("split result carries no bag view")
	}
	wantResult(t, v.run(t, split("s5", 1001, 3, 6)), reject, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID)
	wantResult(t, v.run(t, split("s2", 1001, 0, 6)), reject, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID)
	wantResult(t, v.run(t, split("s3", 1001, 1, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	for slot := 2; slot < 10; slot++ {
		if slot != 4 {
			v.stack(t, int64(2000+slot), bag, "BAG", slot, "mat_c", 1)
		}
	}
	wantResult(t, v.run(t, split("s4", 1001, 1, 0)), reject, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1001`) != 3 {
		t.Error("refused splits changed the source")
	}
}

// 整理：按服务端规则稳定排序到从 0 起的连续格，不改实例本身（ID、数量、模板不变）；
// 同一输入再整理一次结果不变；期望的容器版本过期被拒。
func TestContainerSort(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1003, bag, "BAG", 7, "mat_c", 1)
	v.stack(t, 1001, bag, "BAG", 2, "mat_a", 4)
	v.stack(t, 1002, bag, "BAG", 9, "mat_b", 2)
	rep := v.run(t, sortCmd("o1", kBag))
	wantResult(t, rep, ok, none)
	for want, item := range []int64{1001, 1002, 1003} {
		if got := v.slot(t, item); got != int64(want) {
			t.Errorf("item %d at %d, want %d", item, got, want)
		}
	}
	if v.int(t, `SELECT sum(amount) FROM items`) != 7 || v.int(t, `SELECT count(*) FROM items`) != 3 {
		t.Error("sort changed instances")
	}
	before := v.int(t, `SELECT count(*) FROM item_events`)
	wantResult(t, v.run(t, sortCmd("o2", kBag)), ok, none)
	if v.int(t, `SELECT count(*) FROM item_events`) != before || v.slot(t, 1003) != 2 {
		t.Error("second sort of a sorted bag moved items")
	}
	cver := v.int(t, `SELECT version FROM containers WHERE container_id = $1`, bag)
	wantResult(t, v.run(t, sortCmd("o3", kBag, &pb.ExpectedVersion{TargetId: "101", Version: uint64(cver - 1)})),
		reject, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION)
	wantResult(t, v.run(t, sortCmd("o4", kBag, &pb.ExpectedVersion{TargetId: "101", Version: uint64(cver)})), ok, none)
}
