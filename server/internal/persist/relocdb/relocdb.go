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
//  3. the fee hook (Fees; only a regular teleport, never a compensation,
//     Chargeable): its refusal rolls everything back;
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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Querier is what the position transaction needs of an open transaction:
// a pgx.Tx, or the asset command's transaction (P2-B12 teleport).
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Fees charges a relocation's fee inside the position transaction. Only a
// regular teleport reaches it (Chargeable): recall, respawn, region exits,
// GM moves and compensating relocations are free and keep their reason as
// the recorded source (02_requirements/24 §6.1). The region teleport
// itself is the TELEPORT asset command (domain/transport), which charges
// and moves in the asset transaction through RelocateIn; the hook stays
// for position transactions that may ever carry a fee. A refusal should be
// a *port.Error with the code the player is told; any error rolls the
// relocation back.
type Fees interface {
	Charge(ctx context.Context, tx Querier, r port.Relocation) error
}

// FeeFunc adapts a function to Fees.
type FeeFunc func(ctx context.Context, tx Querier, r port.Relocation) error

// Charge implements Fees.
func (f FeeFunc) Charge(ctx context.Context, tx Querier, r port.Relocation) error {
	return f(ctx, tx, r)
}

// CompensationSuffix ends the request ID of a compensating relocation
// (ISS-273③: <original request ID>:rollback, built by the world's handoff
// rollback; for a teleport the original is the asset command's
// request_id).
const CompensationSuffix = ":rollback"

// IsCompensation reports a compensating relocation (port.Relocation.
// Compensation, set by the world's rollback). It is stored and compared on
// a resend like the rest of the content.
func IsCompensation(r port.Relocation) bool { return r.Compensation }

// OriginalRequestID is the request a compensation rolls back: its request
// ID without the CompensationSuffix (port.Relocation has no field for it
// and world/port is not the B line's). Empty when r is no compensation or
// its ID does not follow the derivation; then nothing is voided.
func OriginalRequestID(r port.Relocation) string {
	if !r.Compensation {
		return ""
	}
	body, ok := strings.CutSuffix(r.RequestID, CompensationSuffix)
	if !ok || body == "" || strings.HasSuffix(body, ":") {
		return ""
	}
	return body
}

// Chargeable reports whether the fee hook runs for r: a teleport that is
// not a compensation.
func Chargeable(r port.Relocation) bool {
	return r.Reason == pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT && !IsCompensation(r)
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
	charge := func() error {
		if s.fees == nil || !Chargeable(r) {
			return nil
		}
		return s.fees.Charge(ctx, tx, r)
	}
	return relocateIn(ctx, tx, s.clk.Now().UTC(), r, reason, charge)
}

// RelocateIn runs the position transaction's steps (lock, replay, arrival,
// world state, record) inside the caller's open transaction, without a fee
// hook: the TELEPORT asset command (P2-B12) debits the fee and moves the
// character in its one transaction. now stamps the rows. A refusal is a
// *port.Error; the caller rolls back on any error.
func RelocateIn(ctx context.Context, q Querier, now time.Time, r port.Relocation) (port.RelocationResult, error) {
	reason, err := reasonCode(r.Reason)
	if err != nil {
		return port.RelocationResult{}, err
	}
	res, err := relocateIn(ctx, q, now.UTC(), r, reason, func() error { return nil })
	if err != nil {
		return port.RelocationResult{}, wrap(r, err)
	}
	return res, nil
}

func relocateIn(ctx context.Context, tx Querier, now time.Time, r port.Relocation, reason string,
	charge func() error) (port.RelocationResult, error) {
	if err := lockCharacter(ctx, tx, r.Character); err != nil {
		return port.RelocationResult{}, err
	}
	if prev, found, err := previous(ctx, tx, r, reason); err != nil || found {
		return prev, err
	}
	if err := charge(); err != nil {
		return port.RelocationResult{}, err
	}
	if err := voidOriginal(ctx, tx, r, reason, now); err != nil {
		return port.RelocationResult{}, err
	}
	return write(ctx, tx, r, reason, now)
}

// voidOriginal records, for a compensation whose original forward request
// has no row yet, a voided row under the original request ID in the same
// transaction (ISS-273③ race: the forward transaction still on its way
// must not commit after its rollback and write the destination again).
// The voided row takes the compensation's maps swapped and a zero landing.
// An original already recorded is left as it is.
func voidOriginal(ctx context.Context, tx Querier, r port.Relocation, reason string, now time.Time) error {
	orig := OriginalRequestID(r)
	if orig == "" || r.From == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO character_relocations (character_id, request_id, reason, from_map_id,
		to_map_id, portal_id, pos_x_mm, pos_y_mm, first_arrival, committed_at, compensation, voided)
		VALUES ($1, $2, $3, $4, $5, '', 0, 0, false, $6, false, true) ON CONFLICT (character_id, request_id) DO NOTHING`,
		int64(r.Character), orig, reason, string(r.To), string(r.From), now); err != nil {
		return fmt.Errorf("void original %q: %w", orig, err)
	}
	return nil
}

// write runs steps 4–6: arrivals, world state, the relocation row.
func write(ctx context.Context, tx Querier, r port.Relocation, reason string, now time.Time) (port.RelocationResult, error) {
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
		to_map_id, portal_id, pos_x_mm, pos_y_mm, first_arrival, committed_at, compensation)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`, int64(r.Character), r.RequestID, reason, string(r.From),
		string(r.To), r.PortalID, r.PosXMM, r.PosYMM, first, now, r.Compensation); err != nil {
		return port.RelocationResult{}, fmt.Errorf("record relocation: %w", err)
	}
	return port.RelocationResult{FirstArrival: first}, nil
}

// lockCharacter takes the character row lock; an unknown character is
// CHARACTER_NOT_FOUND.
func lockCharacter(ctx context.Context, tx Querier, c port.CharacterID) error {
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

// previous reads the committed result of r's request ID, if any. A voided
// row (the request was rolled back before it committed, voidOriginal) is
// refused with REQUEST_ID_REUSED: the closest existing code, since the ID
// is taken by a record other than this content and a resend can never
// succeed; the world treats it as a refused transaction and moves nothing.
func previous(ctx context.Context, tx Querier, r port.Relocation, reason string) (port.RelocationResult, bool, error) {
	var (
		prev             port.Relocation
		prevReason       string
		prevFrom, prevTo string
		first, voided    bool
	)
	err := tx.QueryRow(ctx, `SELECT reason, from_map_id, to_map_id, portal_id, pos_x_mm, pos_y_mm, first_arrival,
		compensation, voided FROM character_relocations WHERE character_id = $1 AND request_id = $2`,
		int64(r.Character), r.RequestID).Scan(&prevReason, &prevFrom, &prevTo, &prev.PortalID, &prev.PosXMM,
		&prev.PosYMM, &first, &prev.Compensation, &voided)
	if errors.Is(err, pgx.ErrNoRows) {
		return port.RelocationResult{}, false, nil
	}
	if err != nil {
		return port.RelocationResult{}, false, fmt.Errorf("read request: %w", err)
	}
	if voided {
		return port.RelocationResult{}, false, &port.Error{Code: pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED,
			Detail: fmt.Sprintf("request %q was voided by its rollback", r.RequestID)}
	}
	same := prevReason == reason && prevFrom == string(r.From) && prevTo == string(r.To) &&
		prev.PortalID == r.PortalID && prev.PosXMM == r.PosXMM && prev.PosYMM == r.PosYMM &&
		prev.Compensation == r.Compensation
	if !same {
		return port.RelocationResult{}, false, &port.Error{Code: pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED,
			Detail: fmt.Sprintf("request %q was committed with other content", r.RequestID)}
	}
	return port.RelocationResult{FirstArrival: first}, true, nil
}

// markArrived records m as reached; true when this insert was the first.
func markArrived(ctx context.Context, tx Querier, r port.Relocation, m port.MapID, now time.Time) (bool, error) {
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
