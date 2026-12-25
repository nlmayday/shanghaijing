package persist_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// ground_drops after 00050 (ISS-331): a drop is either a kill drop (death
// event and draw, source_kind KILL, the default) or the tutorial weapon
// (source_kind TUTORIAL: no death event or draw, the tutorial entitlement
// it was granted under, owned by one character and protected for its whole
// ground life). The new columns are frozen like the others.
func TestGroundDropsTutorialSource(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	mustExec(t, f, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node, seed_version,
		participants, qualification, owner_kind, owner_character_id, plan_hash, config_hash, killed_at, committed_at)
		VALUES ('7', 'qingqiu', 'm01', 1, 'v1', '[]', '{}', 'CHARACTER', $1, 'p', 'c', $2, $2)`, charA, s03t0)
	mustExec(t, f, `INSERT INTO reward_entitlements (entitlement_id, character_id, source_type, source_id, reward_key,
		state, payload, settlement_event_id, created_at, updated_at)
		VALUES (70, $1, 'TUTORIAL', 'tut_forced', 'bundle_tutorial_weapon', 'CREATED', '{}', 'reward:tutorial', $2, $2)`,
		charA, s03t0)
	for i, id := range []int64{9101, 9102, 9103, 9104, 9105} {
		wantOK(t, "ground item", insertItem(t, f, groundItem(id, int64(600+i))))
	}
	exp := s03t0.Add(180_000_000_000)
	tut := func(drop, item int64, death, seq, ent, owner, protected any) error {
		return exec(t, f, `INSERT INTO ground_drops (drop_id, source_kind, death_event_id, draw_seq, entitlement_id, item_id,
			roll_kind, map_id, map_instance, pos_x_mm, pos_y_mm, state, owner_kind, owner_character_id, protected_until,
			expires_at, high_value, monster_entity_id, created_at)
			VALUES ($1, 'TUTORIAL', $2, $3, $4, $5, 'EQUIPMENT', 'w01', 'w01#1', 10, 20, 'PROTECTED', 'CHARACTER', $6, $7,
			$8, false, 0, $9)`, drop, death, seq, ent, item, owner, protected, exp, s03t0)
	}
	wantOK(t, "tutorial drop", tut(600, 9101, nil, nil, 70, charA, exp))
	wantCode(t, "tutorial drop with a death event", tut(601, 9102, "7", 1000, 70, charA, exp), codeCheck)
	wantCode(t, "tutorial drop without entitlement", tut(601, 9102, nil, nil, nil, charA, exp), codeCheck)
	wantCode(t, "tutorial drop that turns public", tut(601, 9102, nil, nil, 70, charA, s03t0), codeCheck)
	wantCode(t, "kill drop without a death event", exec(t, f, `INSERT INTO ground_drops (drop_id, item_id, roll_kind,
		map_id, map_instance, pos_x_mm, pos_y_mm, state, owner_kind, expires_at, monster_entity_id, created_at)
		VALUES (602, 9103, 'EQUIPMENT', 'w01', 'w01#1', 1, 1, 'PUBLIC', 'NONE', $1, 0, $2)`, exp, s03t0), codeCheck)
	wantOK(t, "kill drop defaults to KILL", insertDrop(t, f, 603, 9104, 1000, "PUBLIC", nil, nil))
	if got := iss331Text(t, f, `SELECT source_kind FROM ground_drops WHERE drop_id = 603`); got != "KILL" {
		t.Fatalf("default source kind %s", got)
	}
	wantCode(t, "source kind is frozen", exec(t, f, `UPDATE ground_drops SET source_kind = 'KILL', death_event_id = '7',
		draw_seq = 5, entitlement_id = NULL WHERE drop_id = 600`), codeRestrict)
	wantOK(t, "tutorial drop picked", exec(t, f, `UPDATE ground_drops SET state = 'PICKED', picked_by_character_id = $1,
		picked_request_id = 'tutorial-claim:600', closed_at = $2 WHERE drop_id = 600`, charA, exp))
}

func iss331Text(t *testing.T, f *persisttest.Fixture, sql string) string {
	t.Helper()
	var s string
	if err := f.Pool.QueryRow(t.Context(), sql).Scan(&s); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return s
}
