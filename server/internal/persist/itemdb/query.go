package itemdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

// Peek reads items without locking them (read-only views, P2-B11 sale
// preview); missing IDs are absent from the result.
func (s *Store) Peek(ctx context.Context, ids ...int64) (map[int64]instance.Item, error) {
	out := make(map[int64]instance.Item, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.tx.Query(ctx, `SELECT `+itemColumns+` FROM items WHERE item_id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("itemdb: peek items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("itemdb: peek items: %w", err)
		}
		out[it.ID] = it
	}
	return out, rows.Err()
}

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

// ConsumedBy reads the instance a committed ITEM_USE of the character
// consumed (ISS-275① refund): the stored SUCCESS result of (character,
// request_id) joined to its CONSUMED ledger row by request ID and the
// command's root event, so another character's request with the same ID
// never matches. false when there is no such use (none, refused, failed or
// another operation).
func (s *Store) ConsumedBy(ctx context.Context, character int64, requestID string) (instance.Item, bool, error) {
	row := s.tx.QueryRow(ctx, `SELECT `+itemColumns+` FROM items WHERE item_id = (
		SELECT e.item_id FROM asset_requests r JOIN item_events e
			ON e.request_id = r.request_id AND e.root_event_id = r.root_event_id AND e.event_type = 'CONSUMED'
		WHERE r.character_id = $1 AND r.request_id = $2 AND r.sub_key = '' AND r.operation = 'ITEM_USE'
			AND r.status = 'SUCCESS'
		ORDER BY e.event_id LIMIT 1)`, character, requestID)
	it, err := scanItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return instance.Item{}, false, nil
	}
	if err != nil {
		return instance.Item{}, false, fmt.Errorf("itemdb: consumed by %d/%q: %w", character, requestID, err)
	}
	return it, true, nil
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
