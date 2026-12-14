package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// registerEquip registers ITEM_EQUIP and ITEM_UNEQUIP (P2-B07). The item
// package must bind: wearing checks and the equipment provider both need
// its slots and templates.
func registerEquip(reg *tx.Registry, p *prepared) error {
	b := bind.Bind(p.snap)
	if !b.Item.OK() {
		return fmt.Errorf("equip: item package did not bind: %w", b.Item.Err)
	}
	return inventory.RegisterEquip(reg, inventory.Deps{Stacks: inventory.BindTemplates(p.snap)}, b.Item.Params)
}

// wearStore is the part of itemdb.Store the gear reader uses.
type wearStore interface {
	Loadout(ctx context.Context, character int64) (int64, []itemdb.WornPiece, error)
	Peek(ctx context.Context, ids ...int64) (map[int64]instance.Item, error)
	LoadEquipment(ctx context.Context, itemID int64) (instance.Equipment, error)
}

// gearReader adapts the item store to the world's port.Equipment (P2-B07):
// the worn pieces with the equipped container's version, and one piece for
// a comparison. Each read runs in one read-only snapshot, so a version
// always comes with its pieces. Database failures stay plain errors (the
// world answers UNAVAILABLE); definite answers are *port.Error.
type gearReader struct {
	read func(ctx context.Context, fn func(wearStore) error) error
}

var _ port.Equipment = gearReader{}

// newGearReader reads through pool in read-only repeatable-read
// transactions.
func newGearReader(pool *pgxpool.Pool) gearReader {
	return gearReader{read: func(ctx context.Context, fn func(wearStore) error) error {
		return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
			func(tx pgx.Tx) error { return fn(itemdb.New(tx)) })
	}}
}

// Gear implements port.Equipment.
func (r gearReader) Gear(ctx context.Context, c port.CharacterID) (port.Gear, error) {
	var g port.Gear
	err := r.read(ctx, func(s wearStore) error {
		v, worn, err := s.Loadout(ctx, int64(c))
		if err != nil {
			return err
		}
		g.Version = uint64(max(v, 0))
		for _, w := range worn {
			g.Pieces = append(g.Pieces, gearPiece(w.Item, w.Equipment))
		}
		return nil
	})
	if err != nil {
		return port.Gear{}, fmt.Errorf("gear of %d: %w", c, err)
	}
	return g, nil
}

// Piece implements port.Equipment: an equipment instance character c
// holds (bag, equipped, character warehouse).
func (r gearReader) Piece(ctx context.Context, c port.CharacterID, itemID string) (port.GearPiece, error) {
	id, err := strconv.ParseInt(itemID, 10, 64)
	if err != nil || id <= 0 {
		return port.GearPiece{}, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "item id %q", itemID)
	}
	var p port.GearPiece
	err = r.read(ctx, func(s wearStore) error {
		items, err := s.Peek(ctx, id)
		if err != nil {
			return err
		}
		it, ok := items[id]
		switch {
		case !ok || it.Place.OwnerChar != int64(c):
			return port.Errorf(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND, "item %d of %d", id, c)
		case it.Kind != instance.KindEquipment:
			return port.Errorf(pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH, "item %d is not equipment", id)
		}
		eq, err := s.LoadEquipment(ctx, id)
		if err != nil {
			return err
		}
		p = gearPiece(it, eq)
		return nil
	})
	if err != nil {
		return port.GearPiece{}, fmt.Errorf("piece %d of %d: %w", id, c, err)
	}
	return p, nil
}

// gearPiece is one piece's generation input with where it is worn.
func gearPiece(it instance.Item, eq instance.Equipment) port.GearPiece {
	return port.GearPiece{EquipSlot: it.Place.EquipSlot, InstanceID: strconv.FormatInt(it.ID, 10),
		Input: inventory.PieceInput(it.TemplateID, it.ID, eq)}
}
