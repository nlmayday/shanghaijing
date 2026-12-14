package bind

import (
	"errors"
	"fmt"
	"time"
)

// NPC sale and 24-hour buyback (P2-B11; account/inventory_rules buyback
// references and ACCOUNT-INVENTORY-RULES-V1; 02_requirements/24 §7.1,
// §8.2; 02_requirements/15 §6.2, §8; DEC-2026-155).
const (
	InventoryRulesTable = "account/inventory_rules"

	inventoryParams = "param:ACCOUNT-INVENTORY-RULES-V1/"
	// unlockCooldownRef: irreversible commands, the sale included (P2-B05),
	// wait this long after an unlock (15 §6.2).
	unlockCooldownRef = inventoryParams + "lock.unlock_cooldown_ms"
	// Batch sales keep out the high-value pieces batch salvage keeps out
	// (15 §8 → §6.x: 宝品以上; 24 §7.1: 极品资质、天然极限).
	batchQualitiesRef = inventoryParams + "sell.batch_protected_quality_ids"
	batchBandsRef     = inventoryParams + "sell.batch_protected_aptitude_band_ids"

	// overflowEvictOldest is the only overflow policy (DEC-2026-155).
	overflowEvictOldest = "EVICT_OLDEST"
	// SaleCurrency is the currency NPCs pay and buy back in: spirit stone
	// (24 §7; asset_commands.proto ShopBuyback: empty means spirit stone).
	SaleCurrency = "spirit_stone"
)

// Buyback is the bound sale and buyback rule set.
type Buyback struct {
	// Cap is the buyback list size per character; a sale over it evicts
	// the oldest entries (DEC-2026-155).
	Cap int
	// TTL is how long a sold piece can be bought back, from the sale commit.
	TTL time.Duration
	// UnlockCooldown: a piece unlocked less than this ago is not sold.
	UnlockCooldown time.Duration
	Currency       string
	batchQualities map[string]bool
	batchBands     map[string]bool
}

// BatchProtected reports whether a piece of quality and aptitude band may
// not be part of a batch sale (it can still be sold alone).
func (b Buyback) BatchProtected(quality, band string) bool {
	return b.batchQualities[quality] || b.batchBands[band]
}

// BindBuyback reads the buyback references of account/inventory_rules and
// the batch protection lists, each ID checked against its table.
func BindBuyback(src Source) (Buyback, error) {
	rows := src.ActiveRows(InventoryRulesTable)
	if len(rows) != 1 {
		return Buyback{}, fmt.Errorf("buyback: %s has %d active rows, want 1", InventoryRulesTable, len(rows))
	}
	row := rows[0]
	if p, _ := row["buyback_overflow_policy"].(string); p != overflowEvictOldest {
		return Buyback{}, fmt.Errorf("buyback: overflow policy %q, want %s (DEC-2026-155)", p, overflowEvictOldest)
	}
	r := Resolver{Src: src}
	capRef, _ := row["buyback_list_cap_ref"].(string)
	ttlRef, _ := row["buyback_ttl_ref"].(string)
	n, err1 := r.Int(capRef)
	ttl, err2 := r.Millis(ttlRef)
	cool, err3 := r.Millis(unlockCooldownRef)
	if err := errors.Join(err1, err2, err3); err != nil {
		return Buyback{}, fmt.Errorf("buyback: %w", err)
	}
	if n < 1 || ttl <= 0 || cool < 0 {
		return Buyback{}, fmt.Errorf("buyback: cap %d, ttl %d ms, unlock cooldown %d ms must be positive", n, ttl, cool)
	}
	b := Buyback{Cap: int(n), TTL: time.Duration(ttl) * time.Millisecond,
		UnlockCooldown: time.Duration(cool) * time.Millisecond, Currency: SaleCurrency}
	var err error
	if b.batchQualities, err = idSet(r, src, batchQualitiesRef, "item/qualities", "quality_id"); err != nil {
		return Buyback{}, err
	}
	if b.batchBands, err = idSet(r, src, batchBandsRef, "affix/aptitude_bands", "band_id"); err != nil {
		return Buyback{}, err
	}
	if !hasRow(src, "eco/currencies", "id", SaleCurrency) {
		return Buyback{}, fmt.Errorf("buyback: currency %s not in eco/currencies", SaleCurrency)
	}
	return b, nil
}

// idSet reads an _ids parameter whose every ID must be a key of table.
func idSet(r Resolver, src Source, ref, table, key string) (map[string]bool, error) {
	v, err := r.Value(ref)
	if err != nil {
		return nil, fmt.Errorf("buyback: %w", err)
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("buyback: %s: want a list, got %T", ref, v)
	}
	out := make(map[string]bool, len(list))
	for _, x := range list {
		id, _ := x.(string)
		if !hasRow(src, table, key, id) {
			return nil, fmt.Errorf("buyback: %s: %q not in %s", ref, id, table)
		}
		out[id] = true
	}
	return out, nil
}

func hasRow(src Source, table, key, id string) bool {
	for _, row := range src.ActiveRows(table) {
		if v, _ := row[key].(string); v == id && id != "" {
			return true
		}
	}
	return false
}
