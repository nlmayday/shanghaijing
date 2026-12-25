package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBFilter limits the settlements read: killed at or after Since (zero:
// all).
type DBFilter struct{ Since time.Time }

// businessKill is the business type of the settlement's ledger entries
// (asset/loot BusinessKill).
const businessKill = "KILL_SETTLEMENT"

const settlementsSQL = `SELECT death_event_id, monster_template_id, node, map_id, config_hash, participants, qualification
	FROM kill_settlements WHERE killed_at >= $1 ORDER BY death_event_id`

// auditSQL: every draw with the instance it produced, if any.
const auditSQL = `SELECT a.death_event_id, a.roll_kind, a.roll_path, coalesce(a.recipient_character_id, 0),
		i.source_class, e.quality_id, e.slot_id, e.aptitude_band_id
	FROM kill_loot_audit a
	JOIN kill_settlements s ON s.death_event_id = a.death_event_id
	LEFT JOIN items i ON i.item_id = a.result_item_id
	LEFT JOIN equipment_instances e ON e.item_id = a.result_item_id
	WHERE s.killed_at >= $1 ORDER BY a.death_event_id, a.draw_seq`

// ledgerSQL: the stone and cultivation credited by each settlement, by
// source class.
const ledgerSQL = `SELECT w.business_id, w.source_class, 'stone', sum(w.amount)::bigint
	FROM wallet_entries w JOIN kill_settlements s ON s.death_event_id = w.business_id
	WHERE w.business_type = $2 AND w.direction = 'CREDIT' AND s.killed_at >= $1 GROUP BY 1, 2
	UNION ALL
	SELECT c.business_id, c.source_class, 'cultivation', sum(c.offered_amount)::bigint
	FROM cultivation_entries c JOIN kill_settlements s ON s.death_event_id = c.business_id
	WHERE c.business_type = $2 AND s.killed_at >= $1 GROUP BY 1, 2`

// ReadDB reads the committed settlements (P2-B06: kill_settlements,
// kill_loot_audit, items, equipment_instances, wallet_entries,
// cultivation_entries) as the check's records, in death event order.
func ReadDB(ctx context.Context, pool *pgxpool.Pool, f DBFilter) ([]Death, error) {
	byID := map[string]*Death{}
	var order []string
	rows, err := pool.Query(ctx, settlementsSQL, f.Since)
	if err != nil {
		return nil, fmt.Errorf("lootcheck: settlements: %w", err)
	}
	for rows.Next() {
		d, err := scanSettlement(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		byID[d.Event] = &d
		order = append(order, d.Event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lootcheck: settlements: %w", err)
	}
	if err := readAudit(ctx, pool, f, byID); err != nil {
		return nil, err
	}
	if err := readLedger(ctx, pool, f, byID); err != nil {
		return nil, err
	}
	out := make([]Death, 0, len(order))
	for _, id := range order {
		d := byID[id]
		slices.Sort(d.Classes)
		out = append(out, *d)
	}
	return out, nil
}

func scanSettlement(rows pgx.Rows) (Death, error) {
	var d Death
	var parts, qual []byte
	if err := rows.Scan(&d.Event, &d.Monster, &d.Node, &d.MapID, &d.ConfigHash, &parts, &qual); err != nil {
		return d, fmt.Errorf("lootcheck: settlement row: %w", err)
	}
	var q struct {
		Rule     string  `json:"rule"`
		Eligible []int64 `json:"eligible"`
	}
	if err := json.Unmarshal(qual, &q); err != nil {
		return d, fmt.Errorf("lootcheck: settlement %s qualification: %w", d.Event, err)
	}
	d.Eligible = q.Eligible
	if q.Rule != "CONTRIBUTION" {
		return d, nil
	}
	var ps []struct {
		CharacterID     int64
		ContributionBPS int64
	}
	if err := json.Unmarshal(parts, &ps); err != nil {
		return d, fmt.Errorf("lootcheck: settlement %s participants: %w", d.Event, err)
	}
	d.Weights = map[int64]int64{}
	for _, p := range ps {
		if slices.Contains(d.Eligible, p.CharacterID) {
			d.Weights[p.CharacterID] = p.ContributionBPS
		}
	}
	return d, nil
}

func readAudit(ctx context.Context, pool *pgxpool.Pool, f DBFilter, byID map[string]*Death) error {
	rows, err := pool.Query(ctx, auditSQL, f.Since)
	if err != nil {
		return fmt.Errorf("lootcheck: audit: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ev, kind string
		var path []byte
		var recipient int64
		var class, grade, slot, apt *string
		if err := rows.Scan(&ev, &kind, &path, &recipient, &class, &grade, &slot, &apt); err != nil {
			return fmt.Errorf("lootcheck: audit row: %w", err)
		}
		d := byID[ev]
		if d == nil {
			continue
		}
		var roll struct {
			Path []struct{ Result string }
		}
		if err := json.Unmarshal(path, &roll); err != nil {
			return fmt.Errorf("lootcheck: audit %s roll_path: %w", ev, err)
		}
		r := Roll{Kind: kind, Hit: len(roll.Path) > 0 && roll.Path[0].Result != "", Recipient: recipient}
		if grade != nil && slot != nil && apt != nil {
			r.Equipment = &Equip{Grade: *grade, Slot: *slot, Aptitude: *apt}
		}
		if class != nil {
			addClass(d, *class)
		}
		d.Rolls = append(d.Rolls, r)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("lootcheck: audit: %w", err)
	}
	return nil
}

func readLedger(ctx context.Context, pool *pgxpool.Pool, f DBFilter, byID map[string]*Death) error {
	rows, err := pool.Query(ctx, ledgerSQL, f.Since, businessKill)
	if err != nil {
		return fmt.Errorf("lootcheck: ledger: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ev, class, what string
		var sum int64
		if err := rows.Scan(&ev, &class, &what, &sum); err != nil {
			return fmt.Errorf("lootcheck: ledger row: %w", err)
		}
		d := byID[ev]
		if d == nil {
			continue
		}
		addClass(d, class)
		if what == "stone" {
			d.Stone += sum
		} else {
			d.Cultivation += sum
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("lootcheck: ledger: %w", err)
	}
	return nil
}

func addClass(d *Death, class string) {
	if !slices.Contains(d.Classes, class) {
		d.Classes = append(d.Classes, class)
	}
}
