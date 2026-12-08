package inventory_test

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

const (
	kWH   = pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE
	kAcct = pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE
)

func amounts(pairs ...int64) []*pb.ItemAmount {
	var out []*pb.ItemAmount
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, &pb.ItemAmount{ItemId: strconv.FormatInt(pairs[i], 10), Amount: pairs[i+1]})
	}
	return out
}

func targets(pairs ...int64) []string {
	var out []string
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, strconv.FormatInt(pairs[i], 10))
	}
	return out
}

// deposit and withdraw take item ID and amount pairs.
func deposit(req string, kind pb.ContainerKind, pairs ...int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_DEPOSIT, TargetIds: targets(pairs...),
		Body: &pb.AssetCommand_WarehouseDeposit{WarehouseDeposit: &pb.WarehouseDeposit{Warehouse: kind, Items: amounts(pairs...)}}}
}

func withdraw(req string, kind pb.ContainerKind, pairs ...int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_WITHDRAW, TargetIds: targets(pairs...),
		Body: &pb.AssetCommand_WarehouseWithdraw{WarehouseWithdraw: &pb.WarehouseWithdraw{Warehouse: kind, Items: amounts(pairs...)}}}
}

// runAs executes one command of another character of the same account.
func (v *env) runAs(t *testing.T, actor int64, c *pb.AssetCommand) tx.Reply {
	t.Helper()
	cmd, err := tx.FromProto(tx.ScopeCharacter, actor, acct, c, t0, 1)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd)
}

// placed inserts a stack with a binding at a location (character or account
// warehouse rows carry their own owner columns).
func (v *env) placed(t *testing.T, itemID int64, loc string, container int64, slot int, template, binding string, amount int64) {
	t.Helper()
	ownerChar, ownerAcct, boundOwner := any(char), any(nil), any(nil)
	if loc == "ACCOUNT_WAREHOUSE" {
		ownerChar, ownerAcct = nil, acct
	}
	switch binding {
	case "CHARACTER":
		boundOwner = char
	case "ACCOUNT":
		boundOwner = acct
	}
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, bound_owner_id, source_class, root_event_id,
		location, container_id, container_kind, slot, owner_character_id, owner_account_id, created_at, updated_at)
		VALUES ($1, 'STACK', $2, $3, $4, $5, 'NATURAL', 'drop:d1:1', $6, $7, $6, $8, $9, $10, $11, $11)`,
		itemID, template, amount, binding, boundOwner, loc, container, slot, ownerChar, ownerAcct, t0)
}

func where(t *testing.T, v *env, item int64) (loc string, container, slot int64) {
	t.Helper()
	err := v.f.Pool.QueryRow(context.Background(), `SELECT location, coalesce(container_id, 0), coalesce(slot, -1)
		FROM items WHERE item_id = $1`, item).Scan(&loc, &container, &slot)
	if err != nil {
		t.Fatal(err)
	}
	return loc, container, slot
}

// P2-B08 存入与取出（15§7）：堆叠可存一部分（拆出的新堆叠进仓库第一个空格），数量 0 存整件；
// 取出落背包第一个空格；同一 request_id 重放不再执行；每次存取写账本。
func TestWarehouseDepositAndWithdraw(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	v.stack(t, 1002, bag, "BAG", 1, "mat_b", 2)
	rep := v.run(t, deposit("w1", kWH, 1001, 2))
	wantResult(t, rep, ok, none)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1001`) != 3 ||
		v.int(t, `SELECT amount FROM items WHERE container_id = $1 AND slot = 0 AND template_id = 'mat_a'`, wh) != 2 {
		t.Error("partial deposit: want 3 left in the bag and 2 in warehouse slot 0")
	}
	if _, found := slotOf(rep.Result, kWH, 1001); found {
		t.Error("the bag stack itself must not move on a partial deposit")
	}
	if again := v.run(t, deposit("w1", kWH, 1001, 2)); !again.Replayed {
		t.Error("deposit replay executed again")
	}
	wantResult(t, v.run(t, deposit("w2", kWH, 1001, 0, 1002, 2)), ok, none)
	if loc, c, s := where(t, v, 1001); loc != "CHAR_WAREHOUSE" || c != wh || s != 1 {
		t.Errorf("whole deposit of 1001: %s %d %d", loc, c, s)
	}
	if loc, _, s := where(t, v, 1002); loc != "CHAR_WAREHOUSE" || s != 2 {
		t.Errorf("whole deposit of 1002: %s %d", loc, s)
	}
	wantResult(t, v.run(t, withdraw("w3", kWH, 1002, 0)), ok, none)
	if loc, c, s := where(t, v, 1002); loc != "BAG" || c != bag || s != 0 {
		t.Errorf("withdraw of 1002: %s %d %d", loc, c, s)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE request_id IN ('w1', 'w2', 'w3')`); n != 5 {
		t.Errorf("ledger rows %d, want 5 (split pair, two moves, one move)", n)
	}
}

// 角色绑定物只能进本角色仓库，进账号仓库被拒；经账号仓库转给同账号另一角色，来源、绑定不变
// （BASE-B06）；任务物不能存入；仓库满、背包满各自被拒且什么都不变。
func TestWarehouseRules(t *testing.T) {
	v := newEnv(t)
	v.placed(t, 1001, "BAG", bag, 0, "mat_a", "CHARACTER", 5)
	v.placed(t, 1002, "BAG", bag, 1, "mat_b", "UNBOUND", 4)
	v.stack(t, 1003, quest, "QUEST_BAG", 0, "quest_x", 1)
	wantResult(t, v.run(t, deposit("b1", kAcct, 1001, 0)), reject, pb.ErrorCode_ERROR_CODE_WAREHOUSE_BINDING_FORBIDDEN)
	wantResult(t, v.run(t, deposit("b2", kWH, 1001, 0)), ok, none)
	wantResult(t, v.run(t, deposit("b3", kAcct, 1002, 0)), ok, none)
	wantResult(t, v.runAs(t, other, withdraw("b4", kAcct, 1002, 0)), ok, none)
	if loc, c, _ := where(t, v, 1002); loc != "BAG" || c != bag2 ||
		v.int(t, `SELECT count(*) FROM items WHERE item_id = 1002 AND owner_character_id = $1 AND binding = 'UNBOUND'
			AND source_class = 'NATURAL' AND root_event_id = 'drop:d1:1'`, other) != 1 {
		t.Errorf("transfer through the account warehouse: %s %d", loc, c)
	}
	wantResult(t, v.run(t, deposit("b5", kWH, 1003, 0)), reject, pb.ErrorCode_ERROR_CODE_WAREHOUSE_NOT_ALLOWED)
	// Another character cannot take from this character's warehouse.
	wantResult(t, v.runAs(t, other, withdraw("b6", kWH, 1001, 0)), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)

	for s := 0; s < 10; s++ {
		v.placed(t, int64(3000+s), "ACCOUNT_WAREHOUSE", acctWH, s, "mat_c", "UNBOUND", 1)
	}
	v.stack(t, 1004, bag, "BAG", 2, "mat_c", 1)
	wantResult(t, v.run(t, deposit("b7", kAcct, 1004, 0)), reject, pb.ErrorCode_ERROR_CODE_WAREHOUSE_FULL)
	for s := 3; s < 10; s++ {
		v.stack(t, int64(4000+s), bag, "BAG", s, "mat_c", 1)
	}
	v.stack(t, 1005, bag, "BAG", 0, "mat_c", 1)
	v.stack(t, 1006, bag, "BAG", 1, "mat_c", 1) // bag now full (slots 0-9)
	wantResult(t, v.run(t, withdraw("b8", kWH, 1001, 0)), reject, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if loc, _, _ := where(t, v, 1004); loc != "BAG" {
		t.Error("refused deposit moved the item")
	}
	if loc, _, _ := where(t, v, 1001); loc != "CHAR_WAREHOUSE" {
		t.Error("refused withdraw moved the item")
	}
}

// 两条存入命令抢最后一个空位：只有一条成功，另一条 WAREHOUSE_FULL。
func TestWarehouseLastSlot(t *testing.T) {
	v := newEnv(t)
	for s := 0; s < 9; s++ {
		v.placed(t, int64(3000+s), "ACCOUNT_WAREHOUSE", acctWH, s, "mat_c", "UNBOUND", 1)
	}
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 1)
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (1002, 'STACK', 'mat_b', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $1, 'BAG', 0, $2, $3, $3)`, bag2, other, t0)
	var wg sync.WaitGroup
	reps := make([]tx.Reply, 2)
	for i, c := range []struct {
		actor, item int64
	}{{char, 1001}, {other, 1002}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reps[i] = v.runAs(t, c.actor, deposit("r"+strconv.Itoa(i), kAcct, c.item, 0))
		}()
	}
	wg.Wait()
	won, full := 0, 0
	for _, r := range reps {
		switch {
		case r.Result.GetResult() == ok:
			won++
		case r.Result.GetErrorCode() == pb.ErrorCode_ERROR_CODE_WAREHOUSE_FULL:
			full++
		}
	}
	if won != 1 || full != 1 {
		t.Errorf("won %d full %d, want 1 and 1", won, full)
	}
}
