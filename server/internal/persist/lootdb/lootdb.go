// Package lootdb is the SQL of the kill settlement and ground drop
// transactions (P2-B06): kill_settlements (00013), ground_drops (00027),
// kill_loot_audit (00028), character_progress and cultivation_entries
// (00029, 00030) and equipment_instances.vendor_liability (00031);
// server/internal/persist/README.md §8.9, §8.10.3–§8.10.6. Every function
// runs on a transaction the caller opened (asset/loot owns it); none begins
// or commits.
package lootdb

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// Querier is the part of a pgx transaction (or the asset command's) the
// functions use.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Settlement is one kill_settlements row.
type Settlement struct {
	DeathEvent    string
	MapID         string
	MonsterID     string
	Node          int
	SeedVersion   string
	Participants  []byte // JSON
	Qualification []byte // JSON
	Owner         lootplan.Owner
	PlanHash      string
	ConfigHash    string
	KilledAt      time.Time
	CommittedAt   time.Time
}

// ownerCols renders an owner as owner_kind, owner_character_id,
// owner_party_id.
func ownerCols(o lootplan.Owner) (string, any, any) {
	switch o.Kind {
	case lootplan.OwnerCharacter:
		return string(o.Kind), o.CharacterID, nil
	case lootplan.OwnerParty:
		return string(o.Kind), nil, strconv.FormatInt(o.PartyID, 10)
	}
	return string(lootplan.OwnerNone), nil, nil
}

func scanOwner(kind string, char *int64, party *string) (lootplan.Owner, error) {
	o := lootplan.Owner{Kind: lootplan.OwnerKind(kind)}
	if char != nil {
		o.CharacterID = *char
	}
	if party != nil {
		v, err := strconv.ParseInt(*party, 10, 64)
		if err != nil {
			return o, fmt.Errorf("lootdb: party id %q: %w", *party, err)
		}
		o.PartyID = v
	}
	return o, nil
}

// InsertSettlement writes the settlement row; inserted is false when the
// death already has one (the caller replays it). A concurrent insert of
// the same death waits for the first transaction and then reports false.
func InsertSettlement(ctx context.Context, q Querier, s Settlement) (bool, error) {
	kind, char, party := ownerCols(s.Owner)
	tag, err := q.Exec(ctx, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node,
		seed_version, participants, qualification, owner_kind, owner_character_id, owner_party_id, plan_hash,
		config_hash, killed_at, committed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (death_event_id) DO NOTHING`, s.DeathEvent, s.MapID, s.MonsterID, s.Node, s.SeedVersion,
		s.Participants, s.Qualification, kind, char, party, s.PlanHash, s.ConfigHash, s.KilledAt, s.CommittedAt)
	if err != nil {
		return false, fmt.Errorf("lootdb: insert settlement %s: %w", s.DeathEvent, err)
	}
	return tag.RowsAffected() == 1, nil
}

// StoredSettlement is what a replay needs of a committed settlement.
type StoredSettlement struct {
	PlanHash    string
	CommittedAt time.Time
	Drops       []lootplan.DropStatus
}

// LoadSettlement reads a committed settlement and its drops' current
// states, by drop ID; found is false when the death has none.
func LoadSettlement(ctx context.Context, q Querier, death string) (StoredSettlement, bool, error) {
	var s StoredSettlement
	err := q.QueryRow(ctx, `SELECT plan_hash, committed_at FROM kill_settlements WHERE death_event_id = $1`, death).
		Scan(&s.PlanHash, &s.CommittedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, false, nil
	}
	if err != nil {
		return s, false, fmt.Errorf("lootdb: settlement %s: %w", death, err)
	}
	rows, err := q.Query(ctx, `SELECT drop_id, item_id, state FROM ground_drops WHERE death_event_id = $1
		ORDER BY drop_id`, death)
	if err != nil {
		return s, false, fmt.Errorf("lootdb: drops of %s: %w", death, err)
	}
	defer rows.Close()
	for rows.Next() {
		var d lootplan.DropStatus
		if err := rows.Scan(&d.DropID, &d.ItemID, &d.State); err != nil {
			return s, false, fmt.Errorf("lootdb: drops of %s: %w", death, err)
		}
		s.Drops = append(s.Drops, d)
	}
	s.CommittedAt = s.CommittedAt.UTC()
	return s, true, rows.Err()
}

// ConfigHash is the configuration hash a death was settled on.
func ConfigHash(ctx context.Context, q Querier, death string) (string, error) {
	var h string
	if err := q.QueryRow(ctx, `SELECT config_hash FROM kill_settlements WHERE death_event_id = $1`, death).Scan(&h); err != nil {
		return "", fmt.Errorf("lootdb: config hash of %s: %w", death, err)
	}
	return h, nil
}

// SetVendorLiability stores an equipment instance's vendor sale liability
// accrued at generation (ISS-292).
func SetVendorLiability(ctx context.Context, q Querier, itemID, liability int64) error {
	tag, err := q.Exec(ctx, `UPDATE equipment_instances SET vendor_liability = $2 WHERE item_id = $1`, itemID, liability)
	if err != nil {
		return fmt.Errorf("lootdb: vendor liability of %d: %w", itemID, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("lootdb: vendor liability: no equipment row %d", itemID)
	}
	return nil
}

// SetOriginalOwner writes equipment_instances.original_owner_id when it
// is still empty: the first character to pick a natural drop up (ISS-289).
// A stack or an equipment row that already has one is left alone.
func SetOriginalOwner(ctx context.Context, q Querier, itemID, character int64) error {
	_, err := q.Exec(ctx, `UPDATE equipment_instances SET original_owner_id = $2
		WHERE item_id = $1 AND original_owner_id IS NULL`, itemID, character)
	if err != nil {
		return fmt.Errorf("lootdb: original owner of %d: %w", itemID, err)
	}
	return nil
}

// Audit is one kill_loot_audit row.
type Audit struct {
	DeathEvent   string
	DrawSeq      uint64
	Kind         lootplan.RollKind
	RollPath     []byte // JSON
	Filters      []byte // JSON
	ResultItemID int64
	Recipient    int64
	DropID       int64
	CreatedAt    time.Time
}

// InsertAudit writes one draw's audit row.
func InsertAudit(ctx context.Context, q Querier, a Audit) error {
	_, err := q.Exec(ctx, `INSERT INTO kill_loot_audit (death_event_id, draw_seq, roll_kind, roll_path, filters,
		result_item_id, recipient_character_id, ground_drop_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, a.DeathEvent, int64(a.DrawSeq), string(a.Kind), a.RollPath,
		a.Filters, nz(a.ResultItemID), nz(a.Recipient), nz(a.DropID), a.CreatedAt)
	if err != nil {
		return fmt.Errorf("lootdb: audit %s/%d: %w", a.DeathEvent, a.DrawSeq, err)
	}
	return nil
}

func nz(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func ntime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
