// Package relocdb is the position transaction (P2-S04 位置类事务): the
// PostgreSQL implementation of the world's port.Relocator over
// character_relocations and character_map_arrivals (00020) and the map and
// landing point of character_world_state (00006), server/internal/persist/
// README.md §8.13 (P2-A14 他方请求).
//
// One Relocate is one database transaction, in this order:
//
//  1. lock the character row (characters FOR UPDATE): one relocation per
//     character at a time, and resends of one request wait for the first;
//  2. a committed row for (character, request ID) is the result: a resend
//     returns its first_arrival, the same ID with other content is
//     REQUEST_ID_REUSED;
//  3. the fee hook (Fees, nil until P2-B12): a teleport's fee is charged
//     here, inside the same transaction, and its refusal rolls everything
//     back;
//  4. record the source map and the destination as reached (the
//     destination's insert decides FirstArrival);
//  5. move character_world_state's map and landing point, leaving
//     snapshot_at, HP, MP and the rest alone so the world's next snapshot
//     (taken after the handoff) still replaces the row (ISS-273③: the
//     world's save is the last writer; see README §8.13);
//  6. insert the relocation row.
//
// Commit is the fact; the world runs the handoff only after it.
package relocdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Fees charges a relocation's fee inside the position transaction
// (P2-B12: waystone and region teleport fees; ledger entries and the
// asset request record go through tx). A refusal should be a *port.Error
// with the code the player is told; any error rolls the relocation back.
type Fees interface {
	Charge(ctx context.Context, tx pgx.Tx, r port.Relocation) error
}

// FeeFunc adapts a function to Fees.
type FeeFunc func(ctx context.Context, tx pgx.Tx, r port.Relocation) error

// Charge implements Fees.
func (f FeeFunc) Charge(ctx context.Context, tx pgx.Tx, r port.Relocation) error {
	return f(ctx, tx, r)
}

// Store implements port.Relocator.
type Store struct {
	pool *pgxpool.Pool
	clk  clock.Clock
	fees Fees
}

var _ port.Relocator = (*Store)(nil)

// New returns a store without a fee hook; clk stamps committed_at.
func New(pool *pgxpool.Pool, clk clock.Clock) *Store { return &Store{pool: pool, clk: clk} }

// WithFees returns a copy of s that charges through f.
func (s *Store) WithFees(f Fees) *Store { return &Store{pool: s.pool, clk: s.clk, fees: f} }

// Relocate implements port.Relocator.
func (s *Store) Relocate(ctx context.Context, r port.Relocation) (port.RelocationResult, error) {
	reason, err := reasonCode(r.Reason)
	if err != nil {
		return port.RelocationResult{}, err
	}
	var res port.RelocationResult
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var e error
		res, e = s.relocate(ctx, tx, r, reason)
		return e
	})
	if err != nil {
		return port.RelocationResult{}, wrap(r, err)
	}
	return res, nil
}

// relocate runs steps 1–6 in tx.
func (s *Store) relocate(ctx context.Context, tx pgx.Tx, r port.Relocation, reason string) (port.RelocationResult, error) {
	if err := lockCharacter(ctx, tx, r.Character); err != nil {
		return port.RelocationResult{}, err
	}
	if prev, found, err := previous(ctx, tx, r, reason); err != nil || found {
		return prev, err
	}
	if s.fees != nil {
		if err := s.fees.Charge(ctx, tx, r); err != nil {
			return port.RelocationResult{}, err
		}
	}
	now := s.clk.Now().UTC()
	if r.From != "" && r.From != r.To {
		if _, err := markArrived(ctx, tx, r, r.From, now); err != nil {
			return port.RelocationResult{}, err
		}
	}
	first, err := markArrived(ctx, tx, r, r.To, now)
	if err != nil {
		return port.RelocationResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE character_world_state SET map_id = $2, pos_x_mm = $3, pos_y_mm = $4
		WHERE character_id = $1`, int64(r.Character), string(r.To), r.PosXMM, r.PosYMM); err != nil {
		return port.RelocationResult{}, fmt.Errorf("move world state: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO character_relocations (character_id, request_id, reason, from_map_id,
		to_map_id, portal_id, pos_x_mm, pos_y_mm, first_arrival, committed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, int64(r.Character), r.RequestID, reason, string(r.From),
		string(r.To), r.PortalID, r.PosXMM, r.PosYMM, first, now); err != nil {
		return port.RelocationResult{}, fmt.Errorf("record relocation: %w", err)
	}
	return port.RelocationResult{FirstArrival: first}, nil
}

// lockCharacter takes the character row lock; an unknown character is
// CHARACTER_NOT_FOUND.
func lockCharacter(ctx context.Context, tx pgx.Tx, c port.CharacterID) error {
	var id int64
	err := tx.QueryRow(ctx, `SELECT character_id FROM characters WHERE character_id = $1 FOR UPDATE`, int64(c)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return &port.Error{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, Detail: fmt.Sprintf("character %d", c)}
	}
	if err != nil {
		return fmt.Errorf("lock character: %w", err)
	}
	return nil
}

// previous reads the committed result of r's request ID, if any.
func previous(ctx context.Context, tx pgx.Tx, r port.Relocation, reason string) (port.RelocationResult, bool, error) {
	var (
		prev             port.Relocation
		prevReason       string
		prevFrom, prevTo string
		first            bool
	)
	err := tx.QueryRow(ctx, `SELECT reason, from_map_id, to_map_id, portal_id, pos_x_mm, pos_y_mm, first_arrival
		FROM character_relocations WHERE character_id = $1 AND request_id = $2`, int64(r.Character), r.RequestID).
		Scan(&prevReason, &prevFrom, &prevTo, &prev.PortalID, &prev.PosXMM, &prev.PosYMM, &first)
	if errors.Is(err, pgx.ErrNoRows) {
		return port.RelocationResult{}, false, nil
	}
	if err != nil {
		return port.RelocationResult{}, false, fmt.Errorf("read request: %w", err)
	}
	same := prevReason == reason && prevFrom == string(r.From) && prevTo == string(r.To) &&
		prev.PortalID == r.PortalID && prev.PosXMM == r.PosXMM && prev.PosYMM == r.PosYMM
	if !same {
		return port.RelocationResult{}, false, &port.Error{Code: pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED,
			Detail: fmt.Sprintf("request %q was committed with other content", r.RequestID)}
	}
	return port.RelocationResult{FirstArrival: first}, true, nil
}

// markArrived records m as reached; true when this insert was the first.
func markArrived(ctx context.Context, tx pgx.Tx, r port.Relocation, m port.MapID, now time.Time) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO character_map_arrivals (character_id, map_id, first_arrived_at, request_id)
		VALUES ($1, $2, $3, $4) ON CONFLICT (character_id, map_id) DO NOTHING`,
		int64(r.Character), string(m), now, r.RequestID)
	if err != nil {
		return false, fmt.Errorf("mark %s reached: %w", m, err)
	}
	return tag.RowsAffected() == 1, nil
}

// reasonCode is the column value of a transfer reason (the proto name
// without its prefix, README §8.1).
func reasonCode(r pb.MapTransferReason) (string, error) {
	if r == pb.MapTransferReason_MAP_TRANSFER_REASON_UNSPECIFIED {
		return "", errors.New("relocdb: relocation without a reason")
	}
	name, ok := pb.MapTransferReason_name[int32(r)]
	if !ok {
		return "", fmt.Errorf("relocdb: unknown relocation reason %d", r)
	}
	return strings.TrimPrefix(name, "MAP_TRANSFER_REASON_"), nil
}

// wrap adds context to infrastructure errors; a *port.Error goes back as
// is so the world tells the player its code.
func wrap(r port.Relocation, err error) error {
	var pe *port.Error
	if errors.As(err, &pe) {
		return err
	}
	return fmt.Errorf("relocdb: relocate character %d request %q: %w", r.Character, r.RequestID, err)
}
