package main

import (
	"context"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-D09 read-only query: the inspector reads a character's containers and
// items, wallets, node and cultivation and quests as stored, changes
// nothing, and answers an unknown character CHARACTER_NOT_FOUND.
func TestD09InspectorReadsStoredState(t *testing.T) {
	f := persisttest.New(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for _, sql := range []string{
		`INSERT INTO accounts (account_id, is_test, created_at, updated_at) VALUES (1, true, $1, $1)`,
		`INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance, create_request_id,
			created_at, updated_at) VALUES (11, 1, 0, 'qmj', 'c11', '{}', 'c11', $1, $1)`,
		`INSERT INTO containers (container_id, owner_character_id, kind, capacity, created_at, updated_at)
			VALUES (101, 11, 'BAG', 20, $1, $1)`,
		`INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
			container_id, container_kind, slot, owner_character_id, created_at, updated_at)
			VALUES (5001, 'STACK', 'mat_a', 3, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', 101, 'BAG', 0, 11, $1, $1)`,
		`INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance, created_at, updated_at)
			VALUES (7001, 11, 'spirit_stone', 250, $1, $1)`,
		`INSERT INTO character_progress (character_id, realm_node, cultivation, updated_at) VALUES (11, 3, 42, $1)`,
	} {
		if _, err := f.Pool.Exec(ctx, sql, t0); err != nil {
			t.Fatalf("%q: %v", sql, err)
		}
	}
	in := inspector{pool: f.Pool, accounts: itemdb.New(f.Pool), tests: accountdb.New(f.Pool)}
	resp, err := in.InspectCharacter(ctx, &pb.InspectCharacterRequest{CharacterId: "11"})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.GetTestAccount() || resp.GetAccountId() != "1" || resp.GetNode() != 3 || resp.GetCultivation() != 42 {
		t.Errorf("character %v", resp)
	}
	if len(resp.GetAssets().GetWallets()) != 1 || resp.GetAssets().GetWallets()[0].GetBalance() != 250 {
		t.Errorf("wallets %v", resp.GetAssets().GetWallets())
	}
	if c := resp.GetAssets().GetContainers(); len(c) == 0 || len(c[0].GetSlots()) != 1 || c[0].GetSlots()[0].GetItemId() != "5001" {
		t.Errorf("containers %v", resp.GetAssets().GetContainers())
	}
	if len(resp.GetQuests()) != 0 {
		t.Errorf("quests %v", resp.GetQuests())
	}
	byName, err := in.InspectCharacter(ctx, &pb.InspectCharacterRequest{Name: "c11"})
	if err != nil || byName.GetCharacterId() != "11" || !byName.GetTestAccount() || byName.GetAccountId() != "1" {
		t.Errorf("by name: %v %v", byName, err)
	}
	if _, err := in.InspectCharacter(ctx, &pb.InspectCharacterRequest{Name: "nobody"}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND {
		t.Errorf("unknown name: %v", err)
	}
	_, err = in.InspectCharacter(ctx, &pb.InspectCharacterRequest{CharacterId: "99"})
	if port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND {
		t.Errorf("unknown character: %v", err)
	}
}
