package itemdb

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

// Wearer reads what the wear requirements check of a character (P2-B07):
// its class and realm node. A character without a character_progress row
// is at node 1 (migration 00029). A missing character is
// instance.ErrNotFound.
func (s *Store) Wearer(ctx context.Context, character int64) (string, int, error) {
	var class string
	var node int
	err := s.tx.QueryRow(ctx, `SELECT c.class_id, coalesce(p.realm_node, 1) FROM characters c
		LEFT JOIN character_progress p ON p.character_id = c.character_id WHERE c.character_id = $1`,
		character).Scan(&class, &node)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, fmt.Errorf("%w: character %d", instance.ErrNotFound, character)
	}
	if err != nil {
		return "", 0, fmt.Errorf("itemdb: wearer %d: %w", character, err)
	}
	return class, node, nil
}

// LockLifecycle reads a character's lifecycle state and keeps the row
// share-locked until the transaction ends, so a deletion request cannot
// commit between the check and the change (P2-B08). A missing character is
// instance.ErrNotFound.
func (s *Store) LockLifecycle(ctx context.Context, character int64) (string, error) {
	var state string
	err := s.tx.QueryRow(ctx, `SELECT lifecycle FROM characters WHERE character_id = $1 FOR SHARE`, character).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: character %d", instance.ErrNotFound, character)
	}
	if err != nil {
		return "", fmt.Errorf("itemdb: lifecycle of %d: %w", character, err)
	}
	return state, nil
}

// WornPiece is one equipment instance in a character's equipped container.
type WornPiece struct {
	Item      instance.Item
	Equipment instance.Equipment
}

// Loadout reads the character's worn pieces and the equipped container's
// version (P2-B07: the version of the world's equipment snapshot; every
// change of an equip slot bumps it). A character without an equipped
// container has version 0 and no pieces.
func (s *Store) Loadout(ctx context.Context, character int64) (int64, []WornPiece, error) {
	c, found, err := s.ContainerOf(ctx, character, 0, string(instance.LocEquipped))
	if err != nil || !found {
		return 0, nil, err
	}
	items, err := s.ItemsIn(ctx, c.ID)
	if err != nil {
		return 0, nil, err
	}
	out := make([]WornPiece, 0, len(items))
	for _, it := range items {
		if it.Kind != instance.KindEquipment {
			continue
		}
		eq, err := s.LoadEquipment(ctx, it.ID)
		if err != nil {
			return 0, nil, err
		}
		out = append(out, WornPiece{Item: it, Equipment: eq})
	}
	return c.Version, out, nil
}
