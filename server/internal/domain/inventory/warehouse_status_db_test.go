package inventory_test

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// setLifecycle puts a character into a lifecycle state the way P2-B16 does.
func (v *env) setLifecycle(t *testing.T, character int64, state string) {
	t.Helper()
	v.exec(t, `UPDATE characters SET lifecycle = $2, delete_requested_at = $3, purge_at = $4 WHERE character_id = $1`,
		character, state, t0, t0.Add(7*24*time.Hour))
}

func (v *env) restore(t *testing.T, character int64) {
	t.Helper()
	v.exec(t, `UPDATE characters SET lifecycle = 'ACTIVE', delete_requested_at = NULL, purge_at = NULL WHERE character_id = $1`, character)
}

// P2-B08 角色状态（15§3.3、§7）：回收期内的角色不可登录，自己发起的存取也被拒
// （CHARACTER_PENDING_DELETE），已永久删除的 CHARACTER_NOT_FOUND；什么都不变；恢复后照常。
func TestWarehouseOwnerStatus(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 3)
	v.placed(t, 1002, "CHAR_WAREHOUSE", wh, 0, "mat_b", "UNBOUND", 2)
	v.setLifecycle(t, char, "PENDING_DELETE")
	wantResult(t, v.run(t, deposit("s1", kWH, 1001, 0)), reject, pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE)
	wantResult(t, v.run(t, deposit("s2", kAcct, 1001, 0)), reject, pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE)
	wantResult(t, v.run(t, withdraw("s3", kWH, 1002, 0)), reject, pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE)
	if loc, _, _ := where(t, v, 1001); loc != "BAG" {
		t.Error("refused deposit moved the item")
	}
	if loc, _, _ := where(t, v, 1002); loc != "CHAR_WAREHOUSE" {
		t.Error("refused withdraw moved the item")
	}
	v.setLifecycle(t, char, "PURGED")
	wantResult(t, v.run(t, deposit("s4", kWH, 1001, 0)), reject, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND)
	v.restore(t, char)
	wantResult(t, v.run(t, deposit("s5", kWH, 1001, 0)), ok, none)
	wantResult(t, v.run(t, withdraw("s6", kWH, 1002, 0)), ok, none)
}

// P2-B08 回收期内的角色，其角色仓库不能被同账号其他角色访问；账号仓库不受影响。
func TestWarehousePendingDeleteNotReachable(t *testing.T) {
	v := newEnv(t)
	v.placed(t, 1001, "CHAR_WAREHOUSE", wh, 0, "mat_a", "UNBOUND", 3)
	v.stack(t, 1002, bag, "BAG", 0, "mat_b", 1)
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (1003, 'STACK', 'mat_c', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $1, 'BAG', 0, $2, $3, $3)`, bag2, other, t0)
	v.setLifecycle(t, char, "PENDING_DELETE")
	wantResult(t, v.runAs(t, other, withdraw("n1", kWH, 1001, 0)), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	wantResult(t, v.runAs(t, other, deposit("n2", kWH, 1002, 0)), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	wantResult(t, v.runAs(t, other, deposit("n3", kAcct, 1003, 0)), ok, none)
	if loc, c, _ := where(t, v, 1001); loc != "CHAR_WAREHOUSE" || c != wh {
		t.Errorf("the pending character's warehouse item moved: %s %d", loc, c)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE container_id = $1`, wh); n != 1 {
		t.Errorf("pending character's warehouse holds %d items, want 1", n)
	}
	v.restore(t, char)
	wantResult(t, v.run(t, withdraw("n4", kWH, 1001, 0)), ok, none)
}
