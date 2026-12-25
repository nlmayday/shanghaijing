package lootdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// Drop is one ground_drops row.
type Drop struct {
	DropID int64
	// Source is lootplan.SourceKill (DeathEvent and DrawSeq set) or
	// lootplan.SourceTutorial (Entitlement set; ISS-331).
	Source          string
	DeathEvent      string
	DrawSeq         uint64
	Entitlement     int64
	ItemID          int64
	Kind            lootplan.RollKind
	MapID           string
	MapInstance     string
	PosXMM, PosYMM  int32
	State           lootplan.DropState
	Owner           lootplan.Owner
	ProtectedUntil  time.Time // zero: no protection
	ExpiresAt       time.Time
	HighValue       bool
	MonsterEntityID int64
	PickedBy        int64
	PickedRequestID string
	ClosedAt        time.Time // zero while live
	CreatedAt       time.Time
}

// Live reports a drop that is neither picked, expired nor cancelled.
func (d Drop) Live() bool {
	return d.State == lootplan.StateCreated || d.State == lootplan.StateProtected || d.State == lootplan.StatePublic
}

// OwnerOnly reports a drop only its owner may ever pick (the tutorial
// weapon, ISS-331): it never turns public and is claimed for its owner at
// its expiry instead of being destroyed.
func (d Drop) OwnerOnly() bool { return d.Source == lootplan.SourceTutorial }

// InsertDrop writes a new ground drop (a kill drop when Source is empty).
func InsertDrop(ctx context.Context, q Querier, d Drop) error {
	kind, char, party := ownerCols(d.Owner)
	src, death, seq := lootplan.SourceKill, any(d.DeathEvent), any(int64(d.DrawSeq))
	if d.Source == lootplan.SourceTutorial {
		src, death, seq = d.Source, nil, nil
	}
	_, err := q.Exec(ctx, `INSERT INTO ground_drops (drop_id, source_kind, death_event_id, draw_seq, entitlement_id,
		item_id, roll_kind, map_id, map_instance, pos_x_mm, pos_y_mm, state, owner_kind, owner_character_id,
		owner_party_id, protected_until, expires_at, high_value, monster_entity_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`,
		d.DropID, src, death, seq, nz(d.Entitlement), d.ItemID, string(d.Kind), d.MapID, d.MapInstance, d.PosXMM,
		d.PosYMM, string(d.State), kind, char, party, ntime(d.ProtectedUntil), d.ExpiresAt, d.HighValue,
		d.MonsterEntityID, d.CreatedAt)
	if err != nil {
		return fmt.Errorf("lootdb: insert drop %d: %w", d.DropID, err)
	}
	return nil
}

const dropColumns = `drop_id, source_kind, coalesce(death_event_id, ''), coalesce(draw_seq, 0),
	coalesce(entitlement_id, 0), item_id, roll_kind, map_id, map_instance, pos_x_mm, pos_y_mm,
	state, owner_kind, owner_character_id, owner_party_id, protected_until, expires_at, high_value, monster_entity_id,
	coalesce(picked_by_character_id, 0), coalesce(picked_request_id, ''), closed_at, created_at`

func scanDrop(row pgx.Row) (Drop, error) {
	var d Drop
	var seq int64
	var kind, ownerKind string
	var char *int64
	var party *string
	var protected, closed *time.Time
	err := row.Scan(&d.DropID, &d.Source, &d.DeathEvent, &seq, &d.Entitlement, &d.ItemID, &kind, &d.MapID,
		&d.MapInstance, &d.PosXMM, &d.PosYMM, &d.State, &ownerKind, &char, &party, &protected, &d.ExpiresAt,
		&d.HighValue, &d.MonsterEntityID, &d.PickedBy, &d.PickedRequestID, &closed, &d.CreatedAt)
	if err != nil {
		return d, err
	}
	d.DrawSeq, d.Kind, d.ExpiresAt, d.CreatedAt = uint64(seq), lootplan.RollKind(kind), d.ExpiresAt.UTC(), d.CreatedAt.UTC()
	if protected != nil {
		d.ProtectedUntil = protected.UTC()
	}
	if closed != nil {
		d.ClosedAt = closed.UTC()
	}
	d.Owner, err = scanOwner(ownerKind, char, party)
	return d, err
}

// LockDrop locks a ground drop row (SELECT … FOR UPDATE): pickups and the
// expiry of one drop serialise on it, so only one of them closes it.
// found is false when there is no such drop.
func LockDrop(ctx context.Context, q Querier, dropID int64) (Drop, bool, error) {
	d, err := scanDrop(q.QueryRow(ctx, `SELECT `+dropColumns+` FROM ground_drops WHERE drop_id = $1 FOR UPDATE`, dropID))
	if errors.Is(err, pgx.ErrNoRows) {
		return d, false, nil
	}
	if err != nil {
		return d, false, fmt.Errorf("lootdb: lock drop %d: %w", dropID, err)
	}
	return d, true, nil
}

// GetDrop reads a ground drop row without locking it; found is false when
// there is no such drop.
func GetDrop(ctx context.Context, q Querier, dropID int64) (Drop, bool, error) {
	d, err := scanDrop(q.QueryRow(ctx, `SELECT `+dropColumns+` FROM ground_drops WHERE drop_id = $1`, dropID))
	if errors.Is(err, pgx.ErrNoRows) {
		return d, false, nil
	}
	if err != nil {
		return d, false, fmt.Errorf("lootdb: get drop %d: %w", dropID, err)
	}
	return d, true, nil
}

// Close moves a locked live drop to PICKED (with the picker and request)
// or EXPIRED at closedAt.
func Close(ctx context.Context, q Querier, dropID int64, state lootplan.DropState, picker int64, requestID string,
	closedAt time.Time) error {
	var req any
	if requestID != "" {
		req = requestID
	}
	tag, err := q.Exec(ctx, `UPDATE ground_drops SET state = $2, picked_by_character_id = $3, picked_request_id = $4,
		closed_at = $5 WHERE drop_id = $1 AND state IN ('CREATED', 'PROTECTED', 'PUBLIC')`,
		dropID, string(state), nz(picker), req, closedAt)
	if err != nil {
		return fmt.Errorf("lootdb: close drop %d as %s: %w", dropID, state, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("lootdb: close drop %d: not live", dropID)
	}
	return nil
}

// LiveDrops lists the drops of a map instance that are not closed, with
// what GroundDrop shows, by drop ID (P2-S05 合同 §5 loop restart).
func LiveDrops(ctx context.Context, q Querier, mapInstance string) ([]lootplan.GroundDropRecord, error) {
	return liveRecords(ctx, q, "map instance "+mapInstance, `g.map_instance = $1`, mapInstance)
}

// LiveTutorialDrops lists the character's tutorial weapon drops that are
// not closed (ISS-331; at most one in practice), by drop ID: a reconnect
// hands them to the loop of their map instance again.
func LiveTutorialDrops(ctx context.Context, q Querier, character int64) ([]lootplan.GroundDropRecord, error) {
	return liveRecords(ctx, q, fmt.Sprintf("tutorial of %d", character),
		`g.source_kind = 'TUTORIAL' AND g.owner_character_id = $1`, character)
}

const recordColumns = `g.drop_id, coalesce(g.death_event_id, ''), coalesce(g.draw_seq, 0), g.roll_kind, g.item_id,
	i.template_id, coalesce(e.quality_id, ''), i.amount, i.binding <> 'UNBOUND', g.map_id, g.map_instance, g.pos_x_mm,
	g.pos_y_mm, g.owner_kind, g.owner_character_id, g.owner_party_id, g.state, g.protected_until, g.expires_at,
	g.high_value, g.monster_entity_id`

func liveRecords(ctx context.Context, q Querier, what, where string, arg any) ([]lootplan.GroundDropRecord, error) {
	rows, err := q.Query(ctx, `SELECT `+recordColumns+`
		FROM ground_drops g JOIN items i ON i.item_id = g.item_id
		LEFT JOIN equipment_instances e ON e.item_id = g.item_id
		WHERE `+where+` AND g.state IN ('CREATED', 'PROTECTED', 'PUBLIC') ORDER BY g.drop_id`, arg)
	if err != nil {
		return nil, fmt.Errorf("lootdb: live drops of %s: %w", what, err)
	}
	defer rows.Close()
	var out []lootplan.GroundDropRecord
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("lootdb: live drops of %s: %w", what, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanRecord(rows pgx.Rows) (lootplan.GroundDropRecord, error) {
	var r lootplan.GroundDropRecord
	var death, kind, ownerKind string
	var seq, entity int64
	var char *int64
	var party *string
	var protected *time.Time
	var expires time.Time
	err := rows.Scan(&r.DropID, &death, &seq, &kind, &r.ItemID, &r.TemplateID, &r.QualityID, &r.Amount, &r.Bound,
		&r.MapID, &r.MapInstance, &r.PosXMM, &r.PosYMM, &ownerKind, &char, &party, &r.State, &protected, &expires,
		&r.HighValue, &entity)
	if err != nil {
		return r, err
	}
	if death != "" { // a tutorial drop has no death event (ISS-331)
		if r.DeathEvent, err = lootplan.ParseDeathEventID(death); err != nil {
			return r, err
		}
	}
	r.DrawSeq, r.Kind, r.ExpiresAtUnixMs, r.MonsterEntityID = uint64(seq), lootplan.RollKind(kind), expires.UnixMilli(), uint64(entity)
	if protected != nil {
		r.ProtectedUntilUnixMs = protected.UnixMilli()
	}
	r.Owner, err = scanOwner(ownerKind, char, party)
	return r, err
}
