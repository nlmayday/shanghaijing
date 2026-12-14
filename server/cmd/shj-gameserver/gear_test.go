package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// The formal configuration registers equip and unequip in the asset
// kernel (P2-B07).
func TestEquipRegistered(t *testing.T) {
	data := filepath.Join("..", "..", "..", "data")
	snap, err := loadConfig(settings{configDir: filepath.Join(data, "config"), schemaDir: filepath.Join(data, "schema")})
	if err != nil {
		t.Fatal(err)
	}
	reg := tx.NewRegistry()
	if err := registerEquip(reg, &prepared{snap: snap}); err != nil {
		t.Fatal(err)
	}
	for _, op := range []pb.AssetOperation{pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, pb.AssetOperation_ASSET_OPERATION_ITEM_UNEQUIP} {
		if _, ok := reg.Lookup(op); !ok {
			t.Errorf("%v not registered", op)
		}
	}
}

type fakeWear struct {
	version int64
	worn    []itemdb.WornPiece
	items   map[int64]instance.Item
	eq      map[int64]instance.Equipment
	err     error
}

func (f fakeWear) Loadout(context.Context, int64) (int64, []itemdb.WornPiece, error) {
	return f.version, f.worn, f.err
}

func (f fakeWear) Peek(_ context.Context, ids ...int64) (map[int64]instance.Item, error) {
	out := map[int64]instance.Item{}
	for _, id := range ids {
		if it, ok := f.items[id]; ok {
			out[id] = it
		}
	}
	return out, f.err
}

func (f fakeWear) LoadEquipment(_ context.Context, id int64) (instance.Equipment, error) {
	return f.eq[id], f.err
}

func readerOver(f fakeWear) gearReader {
	return gearReader{read: func(ctx context.Context, fn func(wearStore) error) error { return fn(f) }}
}

// P2-B07：世界的装备读取口经适配读库：身上装备带 EQUIPPED 容器版本、每件的装备位与生成输入；比较读一件，
// 不存在或不属于该角色 ASSET_NOT_FOUND，不是装备 EQUIP_SLOT_MISMATCH，ID 不是数字 INVALID_ARGUMENT，
// 数据库错误保持普通错误（世界回 UNAVAILABLE）。
func TestGearReaderAdapter(t *testing.T) {
	sword := instance.Item{ID: 7, Kind: instance.KindEquipment, TemplateID: "eq_lq_wpn_qm",
		Place: instance.Place{Location: instance.LocEquipped, EquipSlot: "weapon", OwnerChar: 9}}
	eq := instance.Equipment{ItemLevel: 3, Node: 1, SlotID: "weapon", QualityID: "ling", AptitudeMicro: 1_000_000}
	f := fakeWear{version: 5, worn: []itemdb.WornPiece{{Item: sword, Equipment: eq}},
		items: map[int64]instance.Item{7: sword, 8: {ID: 8, Kind: instance.KindStack, Place: instance.Place{OwnerChar: 9}},
			10: {ID: 10, Kind: instance.KindEquipment, Place: instance.Place{OwnerChar: 4}}},
		eq: map[int64]instance.Equipment{7: eq}}
	r := readerOver(f)
	g, err := r.Gear(context.Background(), 9)
	if err != nil || g.Version != 5 || len(g.Pieces) != 1 {
		t.Fatalf("gear %+v %v", g, err)
	}
	p := g.Pieces[0]
	if p.EquipSlot != "weapon" || p.InstanceID != "7" || p.Input.TemplateID != "eq_lq_wpn_qm" || p.Input.ItemLevel != 3 ||
		p.Input.Aptitude != 10000 || p.Input.Grade != "ling" {
		t.Fatalf("piece %+v", p)
	}
	if p, err = r.Piece(context.Background(), 9, "7"); err != nil || p.InstanceID != "7" || p.Input.ItemLevel != 3 {
		t.Fatalf("piece 7: %+v %v", p, err)
	}
	for id, want := range map[string]pb.ErrorCode{"8": pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH,
		"10": pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND, "404": pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND,
		"x": pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT} {
		if _, err := r.Piece(context.Background(), 9, id); port.CodeOf(err) != want {
			t.Errorf("piece %s: %v, want %v", id, err, want)
		}
	}
	var pe *port.Error
	f.err = errors.New("db down")
	r = readerOver(f)
	if _, err := r.Gear(context.Background(), 9); err == nil || errors.As(err, &pe) {
		t.Fatalf("gear db failure %v: want a plain error", err)
	}
	if _, err := r.Piece(context.Background(), 9, "7"); err == nil || errors.As(err, &pe) {
		t.Fatalf("piece db failure %v: want a plain error", err)
	}
}
