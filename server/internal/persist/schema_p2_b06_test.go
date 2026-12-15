package persist_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B06 schema (00027–00031): ground drops, the kill loot audit, character
// progress with its cultivation ledger, and the equipment vendor liability.

func insertDrop(t *testing.T, f *persisttest.Fixture, drop, item int64, seq int, state string, closed, picker any) error {
	t.Helper()
	return exec(t, f, `INSERT INTO ground_drops (drop_id, death_event_id, draw_seq, item_id, roll_kind, map_id, map_instance,
		pos_x_mm, pos_y_mm, state, owner_kind, owner_character_id, protected_until, expires_at, high_value,
		monster_entity_id, picked_by_character_id, picked_request_id, closed_at, created_at)
		VALUES ($1, '7', $2, $3, 'EQUIPMENT', 'qingqiu', 'qingqiu#1', 10, 20, $4, 'CHARACTER', $5, $6, $7, false, 77,
		$8, $9, $10, $6)`, drop, seq, item, state, charA, s03t0, s03t0.Add(60_000_000_000), picker,
		map[bool]any{true: "req-1", false: nil}[picker != nil], closed)
}

// ground_drops (00027): one drop per death and draw, closed_at exactly on
// the terminal states, a picker exactly on PICKED, and a terminal drop is
// frozen; rows are never deleted.
func TestGroundDropsConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	mustExec(t, f, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node, seed_version,
		participants, qualification, owner_kind, owner_character_id, plan_hash, config_hash, killed_at, committed_at)
		VALUES ('7', 'qingqiu', 'm01', 1, 'v1', '[]', '{}', 'CHARACTER', $1, 'p', 'c', $2, $2)`, charA, s03t0)
	for i, id := range []int64{9001, 9002, 9003, 9004} {
		wantOK(t, "ground item", insertItem(t, f, groundItem(id, int64(500+i))))
	}
	wantOK(t, "protected drop", insertDrop(t, f, 500, 9001, 1000, "PROTECTED", nil, nil))
	wantCode(t, "same death and draw again", insertDrop(t, f, 501, 9002, 1000, "PUBLIC", nil, nil), codeUnique)
	wantCode(t, "same item in two drops", insertDrop(t, f, 501, 9001, 1100, "PUBLIC", nil, nil), codeUnique)
	wantCode(t, "picked without picker", insertDrop(t, f, 501, 9002, 1100, "PICKED", s03t0, nil), codeCheck)
	wantCode(t, "expired without closed_at", insertDrop(t, f, 501, 9002, 1100, "EXPIRED", nil, nil), codeCheck)
	wantCode(t, "live with closed_at", insertDrop(t, f, 501, 9002, 1100, "PUBLIC", s03t0, nil), codeCheck)
	wantCode(t, "unknown state", insertDrop(t, f, 501, 9002, 1100, "LOST", nil, nil), codeCheck)
	wantOK(t, "draw seq beyond a smallint is kept", insertDrop(t, f, 502, 9003, 200_000, "PUBLIC", nil, nil))
	wantOK(t, "pick the drop", exec(t, f, `UPDATE ground_drops SET state = 'PICKED', picked_by_character_id = $1,
		picked_request_id = 'r1', closed_at = $2 WHERE drop_id = 500`, charA, s03t0))
	wantCode(t, "terminal drop is frozen", exec(t, f, `UPDATE ground_drops SET state = 'EXPIRED' WHERE drop_id = 500`), codeRestrict)
	wantCode(t, "drops are not deleted", exec(t, f, `DELETE FROM ground_drops WHERE drop_id = 500`), codeRestrict)
	wantCode(t, "live drop cannot move", exec(t, f, `UPDATE ground_drops SET map_instance = 'x' WHERE drop_id = 502`), codeRestrict)
}

// kill_loot_audit (00028): one row per death and draw, append-only.
func TestKillLootAuditConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	mustExec(t, f, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node, seed_version,
		participants, qualification, owner_kind, owner_character_id, plan_hash, config_hash, killed_at, committed_at)
		VALUES ('7', 'qingqiu', 'm01', 1, 'v1', '[]', '{}', 'CHARACTER', $1, 'p', 'c', $2, $2)`, charA, s03t0)
	ins := func(seq int, kind string) error {
		return exec(t, f, `INSERT INTO kill_loot_audit (death_event_id, draw_seq, roll_kind, roll_path, filters, created_at)
			VALUES ('7', $1, $2, '{}', '{}', $3)`, seq, kind, s03t0)
	}
	wantOK(t, "stone draw", ins(300_000, "SPIRIT_STONE"))
	wantCode(t, "same draw again", ins(300_000, "SPIRIT_STONE"), codeUnique)
	wantCode(t, "unknown kind", ins(400_000, "ESSENCE"), codeCheck)
	wantCode(t, "audit rows are not rewritten", exec(t, f, `UPDATE kill_loot_audit SET filters = '[]'`), codeRestrict)
}

// character_progress and cultivation_entries (00029, 00030): progress never
// negative; one entry per business and leg, append-only.
func TestCultivationLedgerConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "progress", exec(t, f, `INSERT INTO character_progress (character_id, realm_node, cultivation, updated_at)
		VALUES ($1, 1, 0, $2)`, charA, s03t0))
	wantCode(t, "negative cultivation", exec(t, f, `UPDATE character_progress SET cultivation = -1`), codeCheck)
	ins := func(id int64, leg string, amount int64) error {
		return exec(t, f, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
			multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class,
			request_id, root_event_id, config_hash, created_at)
			VALUES ($1, $2, $3, $3, $3, '{}', 0, $3, 1, 1, 'KILL_SETTLEMENT', '7', $4, 'NATURAL', 'drop:7', 'drop:7', 'c', $5)`,
			id, charA, amount, leg, s03t0)
	}
	wantOK(t, "entry", ins(1, "char:11:kill", 10))
	wantCode(t, "same business and leg", ins(2, "char:11:kill", 10), codeUnique)
	wantCode(t, "zero amount", ins(3, "char:11:other", 0), codeCheck)
	wantCode(t, "entries are not rewritten", exec(t, f, `UPDATE cultivation_entries SET amount = 5`), codeRestrict)
}

// equipment_instances.vendor_liability (00031, ISS-292): stored at
// generation, never negative, 0 for rows written before.
func TestEquipmentVendorLiability(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "equipment item", insertItem(t, f, bagItem(8001, 0)))
	mustExec(t, f, `INSERT INTO equipment_instances (item_id, item_level, node, slot_id, quality_id,
		aptitude_band_id, aptitude_micro, affixes, base_share, rule_version, seed_branch)
		VALUES (8001, 10, 1, 'weapon', 'q_ling', 'apt_normal', 1000000, '[]', 4500, 'gen-v1', 'RNG_GEN/1')`)
	var got int64
	if err := f.Pool.QueryRow(context.Background(), `SELECT vendor_liability FROM equipment_instances WHERE item_id = 8001`).
		Scan(&got); err != nil || got != 0 {
		t.Fatalf("default liability %d %v", got, err)
	}
	wantCode(t, "negative liability", exec(t, f, `UPDATE equipment_instances SET vendor_liability = -1`), codeCheck)
	wantOK(t, "liability", exec(t, f, `UPDATE equipment_instances SET vendor_liability = 12`))
}
