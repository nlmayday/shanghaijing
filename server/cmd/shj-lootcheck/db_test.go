package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

var dbT0 = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func mustExec(t *testing.T, f *persisttest.Fixture, sql string, args ...any) {
	t.Helper()
	if _, err := f.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// seedSettlement writes one settlement as the P2-B06 transaction writes it:
// the settlement row, an equipment draw with its instance, a failed
// material draw, the stone draw and the stone and cultivation entries.
func seedSettlement(t *testing.T, f *persisttest.Fixture, death string, item int64, class, cfg string) {
	t.Helper()
	mustExec(t, f, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node, seed_version,
		participants, qualification, owner_kind, owner_character_id, plan_hash, config_hash, killed_at, committed_at)
		VALUES ($1, 'w01', 'm108', 1, 'v1',
		'[{"CharacterID":11,"ContributionBPS":7400,"Qualified":true},{"CharacterID":12,"ContributionBPS":2500,"Qualified":true},{"CharacterID":13,"ContributionBPS":100}]',
		'{"rule":"CONTRIBUTION","eligible":[11,12]}', 'NONE', NULL, 'p', $2, $3, $3)`, death, cfg, dbT0)
	mustExec(t, f, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id,
		location, created_at, updated_at) VALUES ($1, 'EQUIPMENT', 'tpl', 1, 'UNBOUND', $2, $3, 'DESTROYED', $4, $4)`,
		item, class, "drop:"+death, dbT0)
	mustExec(t, f, `INSERT INTO equipment_instances (item_id, item_level, node, slot_id, quality_id,
		aptitude_band_id, aptitude_micro, affixes, base_share, rule_version, seed_branch)
		VALUES ($1, 3, 1, 'ring', 'bao', 'normal', 1000000, '[]', 4500, 'gen-v1', 'RNG_GEN/1')`, item)
	audit := func(seq int, kind, path string, item, recipient any) {
		mustExec(t, f, `INSERT INTO kill_loot_audit (death_event_id, draw_seq, roll_kind, roll_path, filters,
			result_item_id, recipient_character_id, created_at) VALUES ($1, $2, $3, $4, '{}', $5, $6, $7)`,
			death, seq, kind, path, item, recipient, dbT0)
	}
	audit(1000, "EQUIPMENT", `{"Path":[{"Step":"SUCCESS","Result":"SUCCESS"}]}`, item, 11)
	audit(200000, "MATERIAL", `{"Path":[{"Step":"SUCCESS","Result":""}]}`, nil, nil)
	audit(300000, "SPIRIT_STONE", `{"Path":[{"Step":"BASE","Result":"3"}]}`, nil, nil)
	mustExec(t, f, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
		multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class,
		request_id, root_event_id, config_hash, created_at)
		VALUES ($1, 11, 40, 40, 40, '{}', 0, 40, 1, 1, 'KILL_SETTLEMENT', $2, 'char:11:kill', 'NATURAL', $3, $3, 'c', $4)`,
		item, death, "drop:"+death, dbT0)
	mustExec(t, f, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount, balance_before,
		balance_after, business_type, business_id, leg, source_class, request_id, root_event_id, config_hash, created_at)
		VALUES ($1, 201, 'spirit_stone', 'CREDIT', 120, 0, 120, 'KILL_SETTLEMENT', $2, 'char:11:kill', 'NATURAL', $3, $3, 'c', $4)`,
		item, death, "drop:"+death, dbT0)
}

// The database mode reads the settlements, the audit rows with their
// instances, the source classes and the stone and cultivation totals.
func TestReadDB(t *testing.T) {
	f := persisttest.New(t)
	for _, a := range []int64{1} {
		mustExec(t, f, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, a, dbT0)
	}
	for _, c := range []int64{11, 12, 13} {
		mustExec(t, f, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, 1, $2, 'qmj', $3, '{}', $3, $4, $4)`,
			c, c-11, "c"+string(rune('a'+c-11)), dbT0)
	}
	mustExec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance, created_at, updated_at)
		VALUES (201, 11, 'spirit_stone', 0, $1, $1)`, dbT0)
	seedSettlement(t, f, "101", 9001, "NATURAL", "cfg-now")
	mustExec(t, f, `UPDATE wallets SET balance = 0`)
	seedSettlement(t, f, "102", 9002, "QUEST", "cfg-now")
	ds, err := ReadDB(context.Background(), f.Pool, DBFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 || ds[0].Event != "101" || ds[1].Event != "102" {
		t.Fatalf("deaths %+v", ds)
	}
	d := ds[0]
	if d.Monster != "m108" || d.Node != 1 || d.MapID != "w01" || d.ConfigHash != "cfg-now" {
		t.Fatalf("settlement %+v", d)
	}
	if !slices.Equal(d.Classes, []string{"NATURAL"}) || !slices.Equal(ds[1].Classes, []string{"NATURAL", "QUEST"}) {
		t.Fatalf("classes %v / %v", d.Classes, ds[1].Classes)
	}
	if !slices.Equal(d.Eligible, []int64{11, 12}) || d.Weights[11] != 7400 || d.Weights[12] != 2500 || len(d.Weights) != 2 {
		t.Fatalf("eligible %v weights %v", d.Eligible, d.Weights)
	}
	if d.Stone != 120 || d.Cultivation != 40 {
		t.Fatalf("stone %d cultivation %d", d.Stone, d.Cultivation)
	}
	if len(d.Rolls) != 3 {
		t.Fatalf("rolls %+v", d.Rolls)
	}
	eq, mat, stone := d.Rolls[0], d.Rolls[1], d.Rolls[2]
	if eq.Kind != KindEquipment || !eq.Hit || eq.Recipient != 11 || eq.Equipment == nil ||
		*eq.Equipment != (Equip{Grade: "bao", Slot: "ring", Aptitude: "normal"}) {
		t.Fatalf("equipment roll %+v", eq)
	}
	if mat.Kind != KindMaterial || mat.Hit || stone.Kind != KindStone {
		t.Fatalf("material %+v stone %+v", mat, stone)
	}
	only, err := ReadDB(context.Background(), f.Pool, DBFilter{Since: dbT0.Add(time.Hour)})
	if err != nil || len(only) != 0 {
		t.Fatalf("since filter: %d deaths, %v", len(only), err)
	}
}
