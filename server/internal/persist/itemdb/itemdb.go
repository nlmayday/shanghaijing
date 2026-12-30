// Package itemdb is the PostgreSQL implementation of instance.Store over one
// open transaction: items, containers, equipment_instances and item_events
// (server/internal/persist/README.md §8.5, §8.6, §8.10.1, §8.10.2; P2-B01).
// It never begins or commits; the asset command executor owns the
// transaction.
package itemdb

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

// Tx is the part of pgx.Tx the store uses.
type Tx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Store implements instance.Store inside one transaction.
type Store struct {
	tx    Tx
	tests testCache
}

var _ instance.Store = (*Store)(nil)

// New wraps an open transaction.
func New(tx Tx) *Store {
	return &Store{tx: tx, tests: testCache{byChar: map[int64]bool{}, byAccount: map[int64]bool{}}}
}

const itemColumns = `item_id, kind, template_id, amount, binding, coalesce(bound_owner_id, 0), source_class,
	root_event_id, coalesce(replaces_item_id, 0), coalesce(source_event_id, ''), coalesce(source_map_id, ''),
	coalesce(source_region, ''), coalesce(source_monster_template_id, ''), location, coalesce(container_id, 0),
	coalesce(container_kind, ''), coalesce(slot, -1), coalesce(equip_slot, ''), coalesce(location_ref_id, 0),
	coalesce(owner_character_id, 0), coalesce(owner_account_id, 0), locked, expires_at, version, acquired_at,
	test_marked`

func scanItem(row pgx.Row) (instance.Item, error) {
	var it instance.Item
	var loc string
	var expires, acquired *time.Time
	err := row.Scan(&it.ID, &it.Kind, &it.TemplateID, &it.Amount, &it.Binding, &it.BoundOwnerID, &it.Source.Class,
		&it.RootEventID, &it.ReplacesItemID, &it.Source.EventID, &it.Source.MapID, &it.Source.Region,
		&it.Source.MonsterTemplateID, &loc, &it.Place.ContainerID, &it.Place.ContainerKind, &it.Place.Slot,
		&it.Place.EquipSlot, &it.Place.RefID, &it.Place.OwnerChar, &it.Place.OwnerAccount, &it.Locked, &expires, &it.Version,
		&acquired, &it.TestMark)
	if err != nil {
		return it, err
	}
	if expires != nil {
		it.ExpiresAt = expires.UTC()
	}
	if acquired != nil {
		it.AcquiredAt = acquired.UTC()
	}
	// An unknown stored value is refused, never read as the bag (TX-014).
	if it.Place.Location, err = instance.ParseLocation(loc); err != nil {
		return it, fmt.Errorf("item %d: %w", it.ID, err)
	}
	return it, nil
}

// Lock implements instance.Store: SELECT … FOR UPDATE one row at a time in
// ascending ID order, so the lock order never depends on a query plan
// (05_technology/02 §2: instances are type 20, same type by stable ID).
func (s *Store) Lock(ctx context.Context, ids ...int64) (map[int64]instance.Item, error) {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	out := make(map[int64]instance.Item, len(sorted))
	for _, itemID := range sorted {
		it, err := scanItem(s.tx.QueryRow(ctx, `SELECT `+itemColumns+` FROM items WHERE item_id = $1 FOR UPDATE`, itemID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: item %d", instance.ErrNotFound, itemID)
		}
		if err != nil {
			return nil, fmt.Errorf("itemdb: lock item %d: %w", itemID, err)
		}
		out[itemID] = it
	}
	return out, nil
}

func nz(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func ns(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func nslot(v int) any {
	if v < 0 {
		return nil
	}
	return v
}

func ntime(v time.Time) any {
	if v.IsZero() {
		return nil
	}
	return v
}

// slotTaken maps a unique-index race on a slot to instance.ErrSlotInvalid.
func slotTaken(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" &&
		(pe.ConstraintName == "items_container_slot_uq" || pe.ConstraintName == "items_equip_slot_uq") {
		return fmt.Errorf("%w: %s", instance.ErrSlotInvalid, pe.ConstraintName)
	}
	return err
}

// Insert implements instance.Store.
func (s *Store) Insert(ctx context.Context, it instance.Item, now time.Time) error {
	p := it.Place
	_, err := s.tx.Exec(ctx, `INSERT INTO items (item_id, kind, template_id, amount, binding, bound_owner_id,
		source_class, root_event_id, replaces_item_id, source_event_id, source_map_id, source_region,
		source_monster_template_id, location, container_id, container_kind, slot, equip_slot, location_ref_id,
		owner_character_id, owner_account_id, locked, expires_at, version, created_at, updated_at, acquired_at,
		test_marked)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21,
		$22, $23, 0, $24, $24, $25, $26)`,
		it.ID, it.Kind, it.TemplateID, it.Amount, it.Binding, nz(it.BoundOwnerID), it.Source.Class, it.RootEventID,
		nz(it.ReplacesItemID), ns(it.Source.EventID), ns(it.Source.MapID), ns(it.Source.Region),
		ns(it.Source.MonsterTemplateID), p.Location, nz(p.ContainerID), ns(p.ContainerKind), nslot(p.Slot),
		ns(p.EquipSlot), nz(p.RefID), nz(p.OwnerChar), nz(p.OwnerAccount), it.Locked, ntime(it.ExpiresAt), now,
		ntime(it.AcquiredAt), it.TestMarked())
	if err != nil {
		return fmt.Errorf("itemdb: insert item %d: %w", it.ID, slotTaken(err))
	}
	return nil
}

// Update implements instance.Store. The test mark is only ever added
// (test_marked OR …, ISS-407; the 00057 trigger refuses clearing it).
func (s *Store) Update(ctx context.Context, it instance.Item, old int64, now time.Time) error {
	p := it.Place
	tag, err := s.tx.Exec(ctx, `UPDATE items SET amount = $3, location = $4, container_id = $5, container_kind = $6,
		slot = $7, equip_slot = $8, location_ref_id = $9, owner_character_id = $10, owner_account_id = $11,
		locked = $13, acquired_at = $14, test_marked = test_marked OR $15, version = version + 1, updated_at = $12
		WHERE item_id = $1 AND version = $2`,
		it.ID, old, it.Amount, p.Location, nz(p.ContainerID), ns(p.ContainerKind), nslot(p.Slot), ns(p.EquipSlot),
		nz(p.RefID), nz(p.OwnerChar), nz(p.OwnerAccount), now, it.Locked, ntime(it.AcquiredAt), it.TestMarked())
	if err != nil {
		return fmt.Errorf("itemdb: update item %d: %w", it.ID, slotTaken(err))
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("itemdb: update item %d: version %d no longer current", it.ID, old)
	}
	return nil
}

func placeCols(p *instance.Place) (any, any, any, any) {
	if p == nil {
		return nil, nil, nil, nil
	}
	return string(p.Location), nz(p.ContainerID), nslot(p.Slot), nz(p.RefID)
}

// Ledger implements instance.Store (item_events is append-only).
func (s *Store) Ledger(ctx context.Context, r instance.LedgerRow) error {
	fl, fc, fs, fr := placeCols(r.From)
	tl, tc, ts, tr := placeCols(&r.To)
	_, err := s.tx.Exec(ctx, `INSERT INTO item_events (event_id, item_id, seq, event_type, from_location, to_location,
		from_container_id, to_container_id, from_slot, to_slot, from_ref_id, to_ref_id, amount_before, amount_after,
		request_id, root_event_id, business_type, business_id, reason, config_hash, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`,
		r.EventID, r.ItemID, r.Seq, r.Type, fl, tl, fc, tc, fs, ts, fr, tr, r.AmountBefore, r.AmountAfter,
		r.RequestID, r.RootEventID, ns(r.BusinessType), ns(r.BusinessID), ns(r.Reason), r.ConfigHash, r.CreatedAt)
	if err != nil {
		return fmt.Errorf("itemdb: ledger %s for item %d: %w", r.Type, r.ItemID, err)
	}
	return nil
}
