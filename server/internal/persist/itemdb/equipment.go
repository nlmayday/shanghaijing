package itemdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

func jsonArray[T any](v []T) ([]byte, error) {
	if v == nil {
		v = []T{}
	}
	return json.Marshal(v)
}

// InsertEquipment implements instance.Store.
func (s *Store) InsertEquipment(ctx context.Context, itemID int64, e instance.Equipment) error {
	affixes, err := jsonArray(e.Affixes)
	if err != nil {
		return fmt.Errorf("%w: affixes: %v", instance.ErrBadInput, err)
	}
	batches, err := jsonArray(e.EnhanceBatches)
	if err != nil {
		return fmt.Errorf("%w: enhance batches: %v", instance.ErrBadInput, err)
	}
	var lineage, pending any
	if e.Lineage != nil {
		if lineage, err = json.Marshal(e.Lineage); err != nil {
			return fmt.Errorf("%w: lineage: %v", instance.ErrBadInput, err)
		}
	}
	if len(e.ReforgePending) > 0 {
		pending = []byte(e.ReforgePending)
	}
	_, err = s.tx.Exec(ctx, `INSERT INTO equipment_instances (item_id, item_level, node, slot_id, quality_id,
		aptitude_band_id, aptitude_micro, affixes, base_share, set_id, unique_id, enhance_level, enhance_batches,
		enhance_surplus, reforge_slot, reforge_count, reforge_pending, progression_entitlement, original_owner_id,
		lineage, vein_tax_right_ref, rule_version, seed_branch)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23)`,
		itemID, e.ItemLevel, e.Node, e.SlotID, e.QualityID, e.AptitudeBandID, e.AptitudeMicro, affixes, e.BaseShare,
		ns(e.SetID), ns(e.UniqueID), e.EnhanceLevel, batches, e.EnhanceSurplus, e.ReforgeSlot, e.ReforgeCount, pending,
		e.ProgressionEntitlement, nz(e.OriginalOwnerID), lineage, nz(e.VeinTaxRightRef), e.RuleVersion, e.SeedBranch)
	if err != nil {
		return fmt.Errorf("itemdb: insert equipment %d: %w", itemID, err)
	}
	return nil
}

// LoadEquipment reads an equipment instance's generation input.
func (s *Store) LoadEquipment(ctx context.Context, itemID int64) (instance.Equipment, error) {
	var e instance.Equipment
	var affixes, batches, lineage, pending []byte
	var setID, uniqueID *string
	var origOwner, vein *int64
	err := s.tx.QueryRow(ctx, `SELECT item_level, node, slot_id, quality_id, aptitude_band_id, aptitude_micro, affixes,
		base_share, set_id, unique_id, enhance_level, enhance_batches, enhance_surplus, reforge_slot, reforge_count,
		reforge_pending, progression_entitlement, original_owner_id, lineage, vein_tax_right_ref, rule_version,
		seed_branch FROM equipment_instances WHERE item_id = $1`, itemID).Scan(&e.ItemLevel, &e.Node, &e.SlotID,
		&e.QualityID, &e.AptitudeBandID, &e.AptitudeMicro, &affixes, &e.BaseShare, &setID, &uniqueID, &e.EnhanceLevel,
		&batches, &e.EnhanceSurplus, &e.ReforgeSlot, &e.ReforgeCount, &pending, &e.ProgressionEntitlement, &origOwner,
		&lineage, &vein, &e.RuleVersion, &e.SeedBranch)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, fmt.Errorf("%w: equipment %d", instance.ErrNotFound, itemID)
	}
	if err != nil {
		return e, fmt.Errorf("itemdb: load equipment %d: %w", itemID, err)
	}
	e.SetID, e.UniqueID, e.OriginalOwnerID, e.VeinTaxRightRef = str(setID), str(uniqueID), deref(origOwner), deref(vein)
	e.ReforgePending = pending
	return e, decodeEquipmentJSON(&e, affixes, batches, lineage)
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func decodeEquipmentJSON(e *instance.Equipment, affixes, batches, lineage []byte) error {
	if err := json.Unmarshal(affixes, &e.Affixes); err != nil {
		return fmt.Errorf("itemdb: equipment affixes: %w", err)
	}
	if err := json.Unmarshal(batches, &e.EnhanceBatches); err != nil {
		return fmt.Errorf("itemdb: equipment enhance batches: %w", err)
	}
	if lineage != nil {
		if err := json.Unmarshal(lineage, &e.Lineage); err != nil {
			return fmt.Errorf("itemdb: equipment lineage: %w", err)
		}
	}
	return nil
}
