package lootdb

import (
	"context"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// Cultivation is one cultivation entry to post (cultivation_entries,
// 00030). Before, After and the nodes are filled by AddCultivation.
type Cultivation struct {
	EntryID      int64
	CharacterID  int64
	Amount       int64
	BaseAmount   int64
	Multipliers  []byte // JSON object of the multiplier zones; all 1 in P2
	Source       string // cultivation source (realm.CultivationSource: KILL, QUEST, ...)
	BusinessType string
	BusinessID   string
	Leg          string
	SourceClass  string
	RequestID    string
	RootEventID  string
	ConfigHash   string
	CreatedAt    time.Time
}

// Posted is a written cultivation entry with the character's values
// before and after it.
type Posted struct {
	Cultivation
	Before, After         int64
	NodeBefore, NodeAfter int
}

// AddCultivation adds an entry's amount to the character's current-node
// cultivation under the progress row's lock (created at node 1 with 0
// when missing) and writes the entry. It does not move the realm node:
// node thresholds and breakthroughs are P2-B09's. Callers posting for
// several characters call it in ascending character ID order.
func AddCultivation(ctx context.Context, q Querier, c Cultivation) (Posted, error) {
	p := Posted{Cultivation: c}
	if _, err := q.Exec(ctx, `INSERT INTO character_progress (character_id, updated_at) VALUES ($1, $2)
		ON CONFLICT (character_id) DO NOTHING`, c.CharacterID, c.CreatedAt); err != nil {
		return p, fmt.Errorf("lootdb: progress of %d: %w", c.CharacterID, err)
	}
	err := q.QueryRow(ctx, `SELECT cultivation, realm_node FROM character_progress WHERE character_id = $1 FOR UPDATE`,
		c.CharacterID).Scan(&p.Before, &p.NodeBefore)
	if err != nil {
		return p, fmt.Errorf("lootdb: lock progress of %d: %w", c.CharacterID, err)
	}
	p.After, p.NodeAfter = p.Before+c.Amount, p.NodeBefore
	if _, err := q.Exec(ctx, `UPDATE character_progress SET cultivation = $2, version = version + 1, updated_at = $3
		WHERE character_id = $1`, c.CharacterID, p.After, c.CreatedAt); err != nil {
		return p, fmt.Errorf("lootdb: progress of %d: %w", c.CharacterID, err)
	}
	// No node and no cap here, so the whole offer arrives: offered_amount =
	// amount (00042, P2-B09c).
	_, err = q.Exec(ctx, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
		multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class, request_id,
		root_event_id, config_hash, created_at)
		VALUES ($1, $2, $3, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
		c.EntryID, c.CharacterID, c.Amount, c.BaseAmount, c.Multipliers, p.Before, p.After, p.NodeBefore, p.NodeAfter,
		c.BusinessType, c.BusinessID, c.Leg, c.SourceClass, c.RequestID, c.RootEventID, c.ConfigHash, c.CreatedAt)
	if err != nil {
		return p, fmt.Errorf("lootdb: cultivation entry %s/%s/%s: %w", c.BusinessType, c.BusinessID, c.Leg, err)
	}
	return p, nil
}

// Credits reads back the cultivation entries one business posted (a
// settled death's, on replay): what reached each character (amount) and
// the grant before a cap (offered_amount, 00042), by character ID.
func Credits(ctx context.Context, q Querier, businessType, businessID string) ([]lootplan.CultivationCredit, error) {
	rows, err := q.Query(ctx, `SELECT character_id, amount, offered_amount FROM cultivation_entries
		WHERE business_type = $1 AND business_id = $2 AND amount >= 0 ORDER BY character_id, entry_id`,
		businessType, businessID)
	if err != nil {
		return nil, fmt.Errorf("lootdb: cultivation of %s/%s: %w", businessType, businessID, err)
	}
	defer rows.Close()
	var out []lootplan.CultivationCredit
	for rows.Next() {
		var c lootplan.CultivationCredit
		if err := rows.Scan(&c.CharacterID, &c.Amount, &c.Offered); err != nil {
			return nil, fmt.Errorf("lootdb: cultivation of %s/%s: %w", businessType, businessID, err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lootdb: cultivation of %s/%s: %w", businessType, businessID, err)
	}
	return out, nil
}
