package progressdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// GMNodeSet is one gm_realm_node_sets row (00049, P2-S06b): the audit of
// a GM realm node set on a test character.
type GMNodeSet struct {
	CharacterID int64
	RequestID   string
	AccountID   int64
	Operator    string
	From, To    int
	ConfigHash  string
	At          time.Time
}

// InsertGMNodeSet writes the audit row in the command's transaction.
func InsertGMNodeSet(ctx context.Context, q Querier, s GMNodeSet) error {
	if _, err := q.Exec(ctx, `INSERT INTO gm_realm_node_sets (character_id, request_id, account_id, operator,
		node_from, node_to, config_hash, set_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		s.CharacterID, s.RequestID, s.AccountID, s.Operator, s.From, s.To, s.ConfigHash, s.At); err != nil {
		return fmt.Errorf("progressdb: gm node set %d/%s: %w", s.CharacterID, s.RequestID, err)
	}
	return nil
}

// GMNodeSetOf reads the audit row of a request; found is false without
// one (the command was refused or never ran).
func GMNodeSetOf(ctx context.Context, q Querier, character int64, requestID string) (GMNodeSet, bool, error) {
	s := GMNodeSet{CharacterID: character, RequestID: requestID}
	err := q.QueryRow(ctx, `SELECT account_id, operator, node_from, node_to, config_hash, set_at FROM gm_realm_node_sets
		WHERE character_id = $1 AND request_id = $2`, character, requestID).
		Scan(&s.AccountID, &s.Operator, &s.From, &s.To, &s.ConfigHash, &s.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return GMNodeSet{}, false, nil
	}
	if err != nil {
		return GMNodeSet{}, false, fmt.Errorf("progressdb: gm node set %d/%s: %w", character, requestID, err)
	}
	return s, true, nil
}

// ClearBonusAbove drops the breakthrough bonus records of the nodes above
// node (ISS-408①: a GM set lowering a test character, so a breakthrough
// back through them adds their capacity again).
func ClearBonusAbove(ctx context.Context, q Querier, character int64, node int) error {
	if _, err := q.Exec(ctx, `UPDATE character_progress SET breakthrough_bonus_applied = ARRAY(
			SELECT b FROM unnest(breakthrough_bonus_applied) AS b WHERE b <= $2::smallint)
		WHERE character_id = $1`, character, node); err != nil {
		return fmt.Errorf("progressdb: clear bonus above %d of %d: %w", node, character, err)
	}
	return nil
}

// Container is a character's container of a kind, locked: its capacity
// and the highest slot an item occupies (-1 when empty).
type Container struct {
	ID       int64
	Capacity int
	MaxSlot  int
}

// LockContainer locks the character's container of a kind and reads its
// highest occupied slot; found is false when the character has none.
func LockContainer(ctx context.Context, q Querier, character int64, kind string) (Container, bool, error) {
	var c Container
	err := q.QueryRow(ctx, `SELECT container_id, capacity FROM containers WHERE owner_character_id = $1 AND kind = $2
		FOR UPDATE`, character, kind).Scan(&c.ID, &c.Capacity)
	if errors.Is(err, pgx.ErrNoRows) {
		return Container{}, false, nil
	}
	if err != nil {
		return Container{}, false, fmt.Errorf("progressdb: lock %s of %d: %w", kind, character, err)
	}
	if err := q.QueryRow(ctx, `SELECT coalesce(max(slot), -1) FROM items WHERE container_id = $1 AND slot IS NOT NULL`,
		c.ID).Scan(&c.MaxSlot); err != nil {
		return Container{}, false, fmt.Errorf("progressdb: slots of container %d: %w", c.ID, err)
	}
	return c, true, nil
}

// SetCapacity sets a container's capacity and raises its version.
func SetCapacity(ctx context.Context, q Querier, container int64, capacity int, now time.Time) error {
	if _, err := q.Exec(ctx, `UPDATE containers SET capacity = $2, version = version + 1, updated_at = $3
		WHERE container_id = $1`, container, capacity, now); err != nil {
		return fmt.Errorf("progressdb: set capacity of container %d: %w", container, err)
	}
	return nil
}
