package world

import (
	"context"
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Rolling back a committed handoff position (ISS-273③; ISS-274⑤). The
// database is the fact: once a handoff's position is committed (its
// position transaction, or a teleport's fee and position transaction) and
// the character does not go after all (it died, the handoff was cancelled
// by damage or combat, a blocked state holds again before leaving, or the
// destination refused the join), the world first commits the reverse
// position transaction and only then leaves the character on the source
// map:
//
//   - the rollback is marked Compensation (the B line's fee hook charges
//     nothing for it) and keeps the original reason;
//   - the rollback's request ID is the committed one plus rollbackSuffix,
//     and every other field comes from the handoff request (From and To
//     swapped, the landing where the character stood when the handoff
//     started, which it could not leave): a resend is the same request, so
//     the B line's idempotency returns the first result;
//   - a failed rollback takes the character off every map without saving
//     its world state (the committed position stands: the next login loads
//     the database position) and disconnects it, as a server drop: the
//     gateway's leave that follows finds no map; it may enter again.
//
// The position transaction keeps leaving snapshot_at alone (relocdb), so a
// world save after a successful rollback still replaces the row.

// rollbackSuffix derives a rollback's request ID from the committed one.
const rollbackSuffix = ":rollback"

// rollbackOf is the reverse position transaction of handoff r from map src
// to map dst.
func rollbackOf(r scene.ExitRequest, src, dst port.MapID) port.Relocation {
	return port.Relocation{Character: r.Character, RequestID: r.RequestID + rollbackSuffix, Reason: transferReason(r),
		From: dst, To: src, PosXMM: int32(r.From.X), PosYMM: int32(r.From.Y), Compensation: true}
}

// fail ends handoff r that does not go: with its position committed, after
// rolling it back (a failed rollback strands the character); code is told.
func (s *Service) fail(ctx context.Context, src *instance, r scene.ExitRequest, committed bool, code pb.ErrorCode) {
	ctx = context.WithoutCancel(ctx) // the run's bound may be over; each send below has its own
	if committed {
		if err := s.rollBack(ctx, src, r); err != nil {
			s.strand(ctx, src, r, r.Conn, err)
			return
		}
	}
	s.endHandoff(src, r, code)
}

// rollBack commits r's rollback (nothing without a Relocator), each send
// bounded by the commit timeout and resent while its outcome is unknown.
func (s *Service) rollBack(ctx context.Context, src *instance, r scene.ExitRequest) error {
	if s.deps.Relocator == nil {
		return nil
	}
	rb := rollbackOf(r, src.mapID, r.Exit.Destination)
	if _, err := s.settle(ctx, rb); err != nil {
		s.deps.Log.Error(ctx, "handoff position rollback failed", slog.Int64("character_id", int64(r.Character)),
			slog.String("request_id", rb.RequestID), slog.String("error", err.Error()))
		return err
	}
	s.deps.Log.Info(ctx, "handoff position rolled back", slog.Int64("character_id", int64(r.Character)),
		slog.String("request_id", rb.RequestID))
	s.emitCompensatedTrip(ctx, rb, r)
	return nil
}

// eventTripCompleted is the B line's transport.trip.completed (ISS-280④,
// telemetry/events.yaml).
const eventTripCompleted = "transport.trip.completed"

// emitCompensatedTrip emits the trip event of a rolled back teleport
// (P2-B12 他方请求③; the B line emits the forward one and cannot see the
// route of a rollback): the original route and risk, the rollback's maps
// and request ID, no fee, compensated. Other rollbacks emit nothing.
// The test mark is the account's, by character ID (ISS-285).
func (s *Service) emitCompensatedTrip(ctx context.Context, rb port.Relocation, r scene.ExitRequest) {
	if transferReason(r) != pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT {
		return
	}
	_ = s.deps.Telemetry.Emit(telemetry.Event{Name: eventTripCompleted, Class: telemetry.ClassDomain,
		OccurredUnixMs: s.deps.Clock.Now().UnixMilli(), Character: int64(r.Character), RequestID: rb.RequestID,
		TestMarked: s.testCharacter(ctx, r.Character), Fields: []telemetry.Field{telemetry.String("route_id", r.Exit.ID), telemetry.String("from_map", string(rb.From)),
			telemetry.String("to_map", string(rb.To)), telemetry.Int("fee", 0), telemetry.String("risk_id", r.Risk),
			telemetry.String("request_id", rb.RequestID), telemetry.Bool("compensated", true)}})
}

// rejoin puts a character whose join on the destination failed back on
// src with the state it left with, once its position is rolled back, and
// tells it the handoff failed.
func (s *Service) rejoin(ctx context.Context, p *presence, src *instance, r scene.ExitRequest, o leaveOut, cause error) {
	c := r.Character
	ctx = context.WithoutCancel(ctx) // the run's bound may be over; each step below has its own
	s.deps.Log.Error(ctx, "region exit join failed", slog.Int64("character_id", int64(c)), slog.String("error", cause.Error()))
	if err := s.rollBack(ctx, src, r); err != nil {
		s.strand(ctx, src, r, o.cr.conn, err)
		return
	}
	actx, cancel := s.cleanupCtx(ctx)
	a, err := s.arrive(actx, src, c, o.cr, o.st) // the MAP_CHANGE snapshot ends the client's loading screen
	cancel()
	if err != nil {
		// Off both maps after MapTransferNotice: without a snapshot the
		// client would wait on its loading screen; disconnect it like a
		// stranded character (the rolled back position stands).
		s.deps.Log.Error(ctx, "region exit rejoin failed", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
		s.strand(ctx, src, r, o.cr.conn, err)
		return
	}
	s.mu.Lock()
	p.entity = a.id
	s.mu.Unlock()
	s.bindInstance(c, src)
	tell := r
	tell.ID = 0 // the rejoined entity has no handoff: EndHandoff only tells
	s.endHandoff(src, tell, port.CodeOf(cause))
}

// strand takes r's character off every map after its rollback failed
// (cause): off src without a save when it is still there, forgotten, and
// disconnected from conn.
func (s *Service) strand(ctx context.Context, src *instance, r scene.ExitRequest, conn port.ConnID, cause error) {
	c := r.Character
	s.deps.Log.Error(ctx, "handoff character taken off every map; the database position stands",
		slog.Int64("character_id", int64(c)), slog.String("request_id", r.RequestID), slog.String("error", cause.Error()))
	s.mu.Lock()
	p, ok := s.present[c]
	s.mu.Unlock()
	if !ok {
		return
	}
	if p.in == src {
		lctx, cancel := s.cleanupCtx(ctx)
		defer cancel()
		if _, err := onLoop(lctx, src.z, func(t zone.Tick) bool {
			_, left := src.sc.Leave(t, c, "", true)
			if left {
				s.emitEnded(t, c, p, port.LeaveDisconnect)
			}
			return left
		}); err != nil {
			s.deps.Log.Error(ctx, "stranded character not taken off its map", slog.Int64("character_id", int64(c)),
				slog.String("error", err.Error()))
		}
		s.unbindCharacter(c, src.z)
	}
	s.release(c, p)
	if conn != "" {
		s.deps.Downlink.Disconnect(conn, port.CodeOf(cause), "position rollback failed")
	}
}
