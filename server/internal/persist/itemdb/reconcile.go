package itemdb

import (
	"context"
	"fmt"
)

// Mismatch is one instance whose row disagrees with its last ledger entry.
type Mismatch struct {
	ItemID   int64
	Location string // items.location
	Ledger   string // to_location of the last ledger entry; empty when none
}

// Reconcile is the BASE-B01 position check: every instance has a ledger,
// and its row — location, container, slot, reference and, while live, the
// amount — equals where its last ledger entry (highest event ID) put it.
// Zero mismatches means no instance moved without a ledger row.
func (s *Store) Reconcile(ctx context.Context) ([]Mismatch, error) {
	rows, err := s.tx.Query(ctx, `SELECT i.item_id, i.location, coalesce(e.to_location, '')
		FROM items i
		LEFT JOIN LATERAL (SELECT to_location, to_container_id, to_slot, to_ref_id, amount_after
			FROM item_events WHERE item_id = i.item_id ORDER BY event_id DESC LIMIT 1) e ON true
		WHERE e.to_location IS DISTINCT FROM i.location
		   OR e.to_container_id IS DISTINCT FROM i.container_id
		   OR e.to_slot IS DISTINCT FROM i.slot
		   OR e.to_ref_id IS DISTINCT FROM i.location_ref_id
		   OR (i.location NOT IN ('CONSUMED', 'DESTROYED') AND e.amount_after IS DISTINCT FROM i.amount)
		ORDER BY i.item_id`)
	if err != nil {
		return nil, fmt.Errorf("itemdb: reconcile: %w", err)
	}
	defer rows.Close()
	var out []Mismatch
	for rows.Next() {
		var m Mismatch
		if err := rows.Scan(&m.ItemID, &m.Location, &m.Ledger); err != nil {
			return nil, fmt.Errorf("itemdb: reconcile: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
