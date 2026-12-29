package reward_test

import (
	"testing"
)

// 总指挥 2026-12-30：退还转入待领取的实例保留原绑定（可能不绑定）。领取时只并进同绑定、同绑定者、
// 同到期的堆叠：不绑定的符不并进背包里绑定的同模板堆叠（否则领取就把它变成绑定），落进空格且仍不绑定。
func TestTakeKeepsUnboundStashPieceApart(t *testing.T) {
	v := newEnv(t, 4)
	const talisman = "item_return_talisman"
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, bound_owner_id, source_class, root_event_id,
		location, container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (8001, 'STACK', $1, 1, 'CHARACTER', $2, 'NATURAL', 'drop:d1:1', 'BAG', $3, 'BAG', 0, $2, $4, $4)`,
		talisman, char, bag, t0)
	v.exec(t, `INSERT INTO pending_claims (pending_claim_id, character_id, seq, state, source_name_key, grants,
		created_at, updated_at) VALUES (61001, $1, 1, 'AVAILABLE', 'loc.x', '[]', $2, $2)`, char, t0)
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id,
		location, location_ref_id, owner_character_id, created_at, updated_at)
		VALUES (8002, 'STACK', $1, 1, 'UNBOUND', 'NATURAL', 'compensation:rt1', 'PENDING_CLAIM', 61001, $2, $3, $3)`,
		talisman, char, t0)
	ok(t, v.take(t, char, "t1", 61001))
	if n := v.int(t, `SELECT amount FROM items WHERE item_id = 8001`); n != 1 {
		t.Errorf("bound stack amount %d, want 1 (the unbound piece merged in)", n)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE item_id = 8002 AND location = 'BAG' AND binding = 'UNBOUND'
		AND bound_owner_id IS NULL`); n != 1 {
		t.Error("the unbound piece did not land in the bag unbound")
	}
}
