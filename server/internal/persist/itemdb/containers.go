package itemdb

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

// Containers implements instance.Store: each container row is locked by an
// UPDATE that bumps its version, in ascending ID order.
func (s *Store) Containers(ctx context.Context, ids []int64, now time.Time) (map[int64]instance.Container, error) {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	out := make(map[int64]instance.Container, len(sorted))
	for _, cid := range slices.Compact(sorted) {
		c := instance.Container{ID: cid}
		var ownerChar, ownerAcct *int64
		err := s.tx.QueryRow(ctx, `UPDATE containers SET version = version + 1, updated_at = $2 WHERE container_id = $1
			RETURNING capacity, kind, owner_character_id, owner_account_id`, cid, now).
			Scan(&c.Capacity, &c.Kind, &ownerChar, &ownerAcct)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("itemdb: lock container %d: %w", cid, err)
		}
		c.OwnerChar, c.OwnerAccount = deref(ownerChar), deref(ownerAcct)
		out[cid] = c
	}
	return out, nil
}

func deref(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

// SlotTaken implements instance.Store.
func (s *Store) SlotTaken(ctx context.Context, self int64, p instance.Place) (bool, error) {
	var taken bool
	err := s.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM items WHERE container_id = $1 AND item_id <> $2
		AND (slot = $3 OR equip_slot = $4))`, p.ContainerID, self, nslot(p.Slot), ns(p.EquipSlot)).Scan(&taken)
	if err != nil {
		return false, fmt.Errorf("itemdb: slot check: %w", err)
	}
	return taken, nil
}

// AccountOf implements instance.Store.
func (s *Store) AccountOf(ctx context.Context, characterID int64) (int64, error) {
	var acct int64
	err := s.tx.QueryRow(ctx, `SELECT account_id FROM characters WHERE character_id = $1`, characterID).Scan(&acct)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("itemdb: account of character %d: %w", characterID, err)
	}
	return acct, nil
}
