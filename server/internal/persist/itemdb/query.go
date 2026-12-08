package itemdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

// ContainerRow is one container row read without locking it (P2-B05).
type ContainerRow struct {
	instance.Container
	Version int64
}

// ContainerOf reads the owner's container of a kind: the character's for
// character kinds, the account's for ACCOUNT_WAREHOUSE. false when the
// owner has none.
func (s *Store) ContainerOf(ctx context.Context, character, account int64, kind string) (ContainerRow, bool, error) {
	q := `SELECT container_id, kind, coalesce(owner_character_id, 0), coalesce(owner_account_id, 0), capacity, version
		FROM containers WHERE owner_character_id = $1 AND kind = $2`
	owner := character
	if kind == "ACCOUNT_WAREHOUSE" {
		q = `SELECT container_id, kind, coalesce(owner_character_id, 0), coalesce(owner_account_id, 0), capacity, version
			FROM containers WHERE owner_account_id = $1 AND kind = $2`
		owner = account
	}
	var c ContainerRow
	err := s.tx.QueryRow(ctx, q, owner, kind).Scan(&c.ID, &c.Kind, &c.OwnerChar, &c.OwnerAccount, &c.Capacity, &c.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, false, nil
	}
	if err != nil {
		return c, false, fmt.Errorf("itemdb: container %s of %d/%d: %w", kind, character, account, err)
	}
	return c, true, nil
}

// ItemsIn reads the live instances of a container (no row locks), by slot.
func (s *Store) ItemsIn(ctx context.Context, containerID int64) ([]instance.Item, error) {
	rows, err := s.tx.Query(ctx, `SELECT `+itemColumns+` FROM items WHERE container_id = $1
		ORDER BY slot NULLS LAST, equip_slot, item_id`, containerID)
	if err != nil {
		return nil, fmt.Errorf("itemdb: items in %d: %w", containerID, err)
	}
	defer rows.Close()
	var out []instance.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("itemdb: items in %d: %w", containerID, err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// LastEventAt returns when the instance last had a ledger row of the given
// type (the unlock cooldown reads the last UNLOCKED); false when never.
func (s *Store) LastEventAt(ctx context.Context, itemID int64, eventType string) (time.Time, bool, error) {
	var at *time.Time
	err := s.tx.QueryRow(ctx, `SELECT max(created_at) FROM item_events WHERE item_id = $1 AND event_type = $2`,
		itemID, eventType).Scan(&at)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("itemdb: last %s of item %d: %w", eventType, itemID, err)
	}
	if at == nil {
		return time.Time{}, false, nil
	}
	return *at, true, nil
}

// ItemAt returns the instance in a grid slot of a container; 0 when free.
func (s *Store) ItemAt(ctx context.Context, containerID int64, slot int) (int64, error) {
	var id int64
	err := s.tx.QueryRow(ctx, `SELECT item_id FROM items WHERE container_id = $1 AND slot = $2`, containerID, slot).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("itemdb: slot %d of %d: %w", slot, containerID, err)
	}
	return id, nil
}
