package inventory_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

const talisman = "item_return_talisman"

// talisman inserts a return-talisman stack in a bag slot with the given
// binding (UNBOUND, CHARACTER to char, ACCOUNT to acct), source class and
// lock state.
func (v *env) talisman(t *testing.T, itemID int64, slot int, amount int64, binding, source string, locked bool) {
	t.Helper()
	var owner any
	switch binding {
	case "CHARACTER":
		owner = char
	case "ACCOUNT":
		owner = acct
	}
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, bound_owner_id, source_class,
		source_event_id, root_event_id, location, container_id, container_kind, slot, owner_character_id, locked,
		created_at, updated_at)
		VALUES ($1, 'STACK', $2, $3, $4, $5, $6, 'test:g1', 'test:g1', 'BAG', $7, 'BAG', $8, $9, $10, $11, $11)`,
		itemID, talisman, amount, binding, owner, source, bag, slot, char, locked, t0)
}

func (v *env) amount(t *testing.T, item int64) int64 {
	t.Helper()
	return v.int(t, `SELECT amount FROM items WHERE item_id = $1`, item)
}

// mergedIn counts the MERGED_IN ledger rows of the refund of useRequestID
// on an item: derived request ID, root compensation:<use>, ITEM_USE_REFUND,
// amount before → after.
func (v *env) mergedIn(t *testing.T, item int64, useRequestID string, before, after int64) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM item_events WHERE item_id = $1 AND event_type = 'MERGED_IN'
		AND request_id = $2 AND root_event_id = $3 AND business_type = 'ITEM_USE_REFUND'
		AND amount_before = $4 AND amount_after = $5`,
		item, inventory.RefundRequestID(useRequestID), "compensation:"+useRequestID, before, after)
}

// ISS-277① 退还先并回原来那一堆（用掉一张后必有一个数量位），即使旁边还有同属性的堆；不新建实例，
// 原堆记一行 MERGED_IN（派生 request_id、根事件 compensation:<原请求>）。重复退还返回原结果，
// 不再多给、不再记账。
func TestRefundMergesBackIntoTheOriginalStack(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 3, "CHARACTER", "TEST", false)
	v.talisman(t, 1002, 1, 5, "CHARACTER", "TEST", false)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	first := v.refund(t, char, "rt1")
	wantResult(t, first, ok, none)
	if again := v.refund(t, char, "rt1"); !again.Replayed {
		t.Error("a repeated refund was not the stored result")
	}
	if a, b := v.amount(t, 1001), v.amount(t, 1002); a != 3 || b != 5 {
		t.Errorf("amounts %d, %d, want 3, 5 (back into the original stack)", a, b)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1`, talisman); n != 2 {
		t.Errorf("talisman rows %d, want 2 (no new instance)", n)
	}
	if v.mergedIn(t, 1001, "rt1", 2, 3) != 1 {
		t.Error("want one MERGED_IN ledger row on the original stack")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE request_id = $1`, inventory.RefundRequestID("rt1")); n != 1 {
		t.Errorf("refund ledger rows %d, want 1", n)
	}
}

// 原堆用完不在了：并入同模板、同绑定、同来源（测试标记）、同锁定状态且未满的其他堆；满的那堆跳过。
func TestRefundMergesIntoAnotherMatchingStack(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 1, "CHARACTER", "TEST", false)
	v.talisman(t, 1003, 1, 20, "CHARACTER", "TEST", false) // at the single-slot limit
	v.talisman(t, 1002, 3, 2, "CHARACTER", "TEST", false)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.refund(t, char, "rt1"), ok, none)
	if a, b := v.amount(t, 1002), v.amount(t, 1003); a != 3 || b != 20 {
		t.Errorf("amounts %d, %d, want 3, 20", a, b)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE root_event_id = 'compensation:rt1'`); n != 0 {
		t.Errorf("%d new instances, want the refund merged", n)
	}
	if v.mergedIn(t, 1002, "rt1", 2, 3) != 1 {
		t.Error("want one MERGED_IN ledger row on the matching stack")
	}
}

// 绑定不同、测试标记不同、锁定状态不同的堆都不并：退还另建一份占最低空格。
func TestRefundSkipsStacksOfOtherAttributes(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 1, "CHARACTER", "TEST", false)
	v.talisman(t, 1002, 1, 2, "UNBOUND", "TEST", false)
	v.talisman(t, 1003, 2, 2, "ACCOUNT", "TEST", false)
	v.talisman(t, 1004, 3, 2, "CHARACTER", "NATURAL", false)
	v.talisman(t, 1005, 4, 2, "CHARACTER", "TEST", true)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.refund(t, char, "rt1"), ok, none)
	for _, id := range []int64{1002, 1003, 1004, 1005} {
		if n := v.amount(t, id); n != 2 {
			t.Errorf("stack %d has %d, want 2 (not merged)", id, n)
		}
	}
	q := `SELECT count(*) FROM items WHERE root_event_id = 'compensation:rt1' AND amount = 1 AND slot = 0
		AND binding = 'CHARACTER' AND source_class = 'TEST' AND NOT locked`
	if v.int(t, q) != 1 {
		t.Error("want a new one-piece stack in the lowest free slot")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE event_type = 'MERGED_IN'`); n != 0 {
		t.Errorf("%d MERGED_IN rows, want none", n)
	}
}

// ISS-277② 并不进又没有空格：仍回 BAG_FULL，不给物品、不记账；拒绝存好之后发一条审计事件
// asset.refund.failed（角色、模板、原请求）并写一行告警日志；重复退还返回原拒绝，不再发事件。
func TestRefundBagFullAudits(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 1, "CHARACTER", "TEST", false)
	v.talisman(t, 1002, 1, 20, "CHARACTER", "TEST", false)
	v.talisman(t, 1003, 2, 2, "UNBOUND", "TEST", false)
	v.talisman(t, 1004, 3, 2, "CHARACTER", "TEST", true)
	for i := int64(4); i < 10; i++ {
		v.stack(t, 1000+i+1, bag, "BAG", int(i), "mat_ref_lq", 1)
	}
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	v.stack(t, 1100, bag, "BAG", 0, "mat_ref_lq", 1)
	before := v.int(t, `SELECT count(*) FROM item_events`)
	wantResult(t, v.refund(t, char, "rt1"), reject, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if n := v.int(t, `SELECT count(*) FROM item_events`); n != before {
		t.Errorf("a refused refund wrote %d ledger rows", n-before)
	}
	evs, refused := v.events.named("asset.refund.failed")
	if len(evs) != 1 || len(refused) != 0 {
		t.Fatalf("refund failure events %+v, registry refusals %v", evs, refused)
	}
	ev := evs[0]
	tpl, _ := field(ev, "template_id")
	orig, _ := field(ev, "use_request_id")
	who, _ := field(ev, "character_id")
	if tpl.Str != talisman || orig.Str != "rt1" || who.Int != char || ev.Character != char ||
		ev.RequestID != inventory.RefundRequestID("rt1") {
		t.Errorf("refund failure event %+v", ev)
	}
	log := v.logs.String()
	for _, want := range []string{"level=WARN", "asset.refund.failed", "template_id=" + talisman, "use_request_id=rt1",
		"character_id=11"} {
		if !strings.Contains(log, want) {
			t.Errorf("warning log lacks %q: %s", want, log)
		}
	}
	if again := v.refund(t, char, "rt1"); !again.Replayed {
		t.Error("a repeated refund was not the stored refusal")
	}
	if evs, _ := v.events.named("asset.refund.failed"); len(evs) != 1 {
		t.Errorf("a replay emitted the failure again: %d events", len(evs))
	}
}
