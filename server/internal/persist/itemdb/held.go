package itemdb

import (
	"context"
	"fmt"
)

// LedgerCreated reports whether the instance ledger has a CREATED row of a
// business (item_events business_type, business_id): the starter weapon is
// granted once per character whatever has become of it since (ISS-305①;
// partial index item_events_starter_idx, migration 00036).
func (s *Store) LedgerCreated(ctx context.Context, businessType, businessID string) (bool, error) {
	var ok bool
	err := s.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM item_events WHERE business_type = $1 AND business_id = $2
		AND event_type = 'CREATED')`, businessType, businessID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("itemdb: ledger %s %s: %w", businessType, businessID, err)
	}
	return ok, nil
}

// HoldsEquipment reports whether the character holds an equipment instance
// of one of the templates in its bag, equipped, in its character warehouse,
// or in its account's warehouse.
func (s *Store) HoldsEquipment(ctx context.Context, character, account int64, templates []string) (bool, error) {
	var ok bool
	err := s.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM items WHERE kind = 'EQUIPMENT' AND template_id = ANY($3)
		AND ((location IN ('BAG', 'EQUIPPED', 'CHAR_WAREHOUSE') AND owner_character_id = $1)
			OR (location = 'ACCOUNT_WAREHOUSE' AND owner_account_id = $2)))`, character, account, templates).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("itemdb: equipment held by %d/%d: %w", character, account, err)
	}
	return ok, nil
}
