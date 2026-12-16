package assetview_test

import (
	"context"
	"slices"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

var t0 = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

const (
	acctA = int64(1)
	acctB = int64(2)
	charA = int64(11)
	charB = int64(12)
)

func seed(t *testing.T, f *persisttest.Fixture) {
	t.Helper()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatalf("seed %q: %v", sql, err)
		}
	}
	for i, a := range []int64{acctA, acctB} {
		exec(`INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, a, t0)
		exec(`INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', $3, '{}', $3, $4, $4)`,
			[]int64{charA, charB}[i], a, []string{"甲", "乙"}[i], t0)
	}
	exec(`INSERT INTO containers (container_id, kind, owner_character_id, capacity, version, created_at, updated_at)
		VALUES (101, 'BAG', $1, 30, 4, $2, $2), (103, 'EQUIPPED', $1, 10, 0, $2, $2), (201, 'BAG', $3, 30, 0, $2, $2)`, charA, t0, charB)
	exec(`INSERT INTO containers (container_id, kind, owner_account_id, capacity, created_at, updated_at)
		VALUES (105, 'ACCOUNT_WAREHOUSE', $1, 60, $2, $2)`, acctA, t0)
	item := `INSERT INTO items (item_id, kind, template_id, amount, binding, bound_owner_id, source_class, root_event_id,
		location, container_id, container_kind, slot, equip_slot, owner_character_id, owner_account_id, expires_at, version,
		source_map_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'drop:d-1:1', $8, $9, $8, $10, $11, $12, $13, $14, $15, 'w01', $16, $16)`
	exec(item, 1001, "STACK", "mat_iron", 7, "UNBOUND", nil, "NATURAL", "BAG", 101, 3, nil, charA, nil, t0.Add(time.Hour), 2, t0)
	exec(item, 1002, "EQUIPMENT", "eq_sword_01", 1, "CHARACTER", charA, "GM", "EQUIPPED", 103, nil, "weapon", charA, nil, nil, 0, t0)
	exec(item, 1003, "STACK", "mat_wood", 2, "UNBOUND", nil, "NATURAL", "ACCOUNT_WAREHOUSE", 105, 0, nil, nil, acctA, nil, 0, t0)
	exec(item, 2001, "STACK", "mat_iron", 9, "UNBOUND", nil, "NATURAL", "BAG", 201, 0, nil, charB, nil, nil, 0, t0)
	exec(`INSERT INTO equipment_instances (item_id, item_level, node, slot_id, quality_id, aptitude_band_id, aptitude_micro,
		affixes, base_share, set_id, enhance_level, rule_version, seed_branch)
		VALUES (1002, 12, 3, 'weapon', 'ling', 'rare', 1080000, '[{"affix_id":"atk_pct","tier":2,"value":150}]', 5000,
		NULL, 4, 'r1', 'b1')`)
	exec(`INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance, version, created_at, updated_at)
		VALUES (501, $1, 'spirit_stone', 120, 3, $2, $2), (502, $3, 'spirit_stone', 5, 0, $2, $2)`, charA, t0, charB)
}

func container(v *pb.AssetViewSync, k pb.ContainerKind) *pb.ContainerView {
	for _, c := range v.GetContainers() {
		if c.GetKind() == k {
			return c
		}
	}
	return nil
}

// P2-B04: the read-only view is read from the database: every container
// kind (an absent container with capacity 0), its slots with stack and
// instance details, and the wallets; nothing of other characters.
func TestReadViewFromTheDatabase(t *testing.T) {
	f := persisttest.New(t)
	seed(t, f)
	r := assetview.New(f.Pool)
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	v, err := r.ReadView(ctx, charA, acctA, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !v.GetFull() || !slices.Equal(v.GetKindsIncluded(), []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS,
		pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}) || len(v.GetContainers()) != 5 {
		t.Fatalf("view %v", v)
	}
	bag := container(v, pb.ContainerKind_CONTAINER_KIND_BAG)
	if bag.GetContainerId() != "101" || bag.GetCapacity() != 30 || bag.GetVersion() != 4 || len(bag.GetSlots()) != 1 ||
		bag.GetSlots()[0].GetSlot() != 3 || bag.GetSlots()[0].GetItemId() != "1001" {
		t.Errorf("bag %v", bag)
	}
	if eq := container(v, pb.ContainerKind_CONTAINER_KIND_EQUIPPED); len(eq.GetSlots()) != 1 || eq.GetSlots()[0].GetEquipSlot() != "weapon" {
		t.Errorf("equipped %v", eq)
	}
	if wh := container(v, pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE); wh.GetCapacity() != 60 || len(wh.GetSlots()) != 1 {
		t.Errorf("account warehouse %v", wh)
	}
	if q := container(v, pb.ContainerKind_CONTAINER_KIND_QUEST_BAG); q == nil || q.GetCapacity() != 0 || q.GetContainerId() != "" {
		t.Errorf("absent quest bag %v", q)
	}
	if len(v.GetStacks()) != 2 || len(v.GetItems()) != 1 {
		t.Fatalf("stacks %v items %v", v.GetStacks(), v.GetItems())
	}
	s := v.GetStacks()[0]
	if s.GetStackId() != "1001" || s.GetTemplateId() != "mat_iron" || s.GetAmount() != 7 || s.GetBinding() != pb.Binding_BINDING_UNBOUND ||
		s.GetSourceClass() != pb.SourceClass_SOURCE_CLASS_NATURAL || s.GetExpiresAtUnixMs() != t0.Add(time.Hour).UnixMilli() ||
		s.GetVersion() != 2 || s.GetLocation() != pb.ItemLocation_ITEM_LOCATION_BAG || s.GetTestMarked() {
		t.Errorf("stack %v", s)
	}
	it := v.GetItems()[0]
	if it.GetInstanceId() != "1002" || it.GetTemplateId() != "eq_sword_01" || it.GetBinding() != pb.Binding_BINDING_CHARACTER ||
		!it.GetTestMarked() || it.GetLocation() != pb.ItemLocation_ITEM_LOCATION_EQUIPPED || it.GetSourceMapId() != "w01" ||
		it.GetCreatedAtUnixMs() != t0.UnixMilli() {
		t.Errorf("item %v", it)
	}
	// The equipment generation inputs (07 §15.1, player-visible part).
	if it.GetItemLevel() != 12 || it.GetNode() != 3 || it.GetSlotId() != "weapon" || it.GetQualityId() != "ling" ||
		it.GetAptitudeBandId() != "rare" || it.GetAptitudeMicro() != 1_080_000 || it.GetEnhanceLevel() != 4 ||
		it.GetSetId() != "" || len(it.GetAffixes()) != 1 || it.GetAffixes()[0].GetAffixId() != "atk_pct" ||
		it.GetAffixes()[0].GetTier() != 2 || it.GetAffixes()[0].GetValue() != 150 {
		t.Errorf("equipment inputs %v", it)
	}
	if len(v.GetWallets()) != 1 || v.GetWallets()[0].GetBalance() != 120 || v.GetWallets()[0].GetVersion() != 3 {
		t.Errorf("wallets %v", v.GetWallets())
	}
	// base_share 不进视图（07 §15.1 只列玩家可见的生成输入），由 BaseShares 单独读给展示属性用。
	shares, err := assetview.BaseShares(ctx, f.Pool, []int64{1001, 1002, 9999})
	if err != nil {
		t.Fatal(err)
	}
	if len(shares) != 1 || shares[1002] != 5000 {
		t.Errorf("base shares %v, want only 1002 = 5000", shares)
	}
	w, err := r.ReadView(ctx, charA, acctA, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.GetContainers()) != 0 || len(w.GetWallets()) != 1 ||
		!slices.Equal(w.GetKindsIncluded(), []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}) {
		t.Errorf("wallets only %v", w)
	}
}
