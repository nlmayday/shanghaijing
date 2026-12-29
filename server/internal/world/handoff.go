package world

import (
	"context"
	"log/slog"
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Region exit handoff (P2-A14; 05_technology/02 §1.1 failure 4). The
// source loop detects the player walking into an exit and marks the
// handoff (scene.Exit; moving and casting are locked until it ends,
// ISS-273④); this goroutine then, outside every loop:
//
//  1. checks the destination map runs here (else WORLD_MAP_UNAVAILABLE);
//  2. waits, polling the source loop once a tick, until the character has
//     no asset command in flight, at most asset_tx.commit_timeout_ms from
//     the entry (else WORLD_BUSY: the character stays and may walk in
//     again); damage or combat meanwhile cancels the handoff, and once the
//     commands settled the exit's blocked states are checked again;
//  3. commits the position transaction (port.Relocator, P2-S04: new map,
//     landing point, first arrival) and stops on its refusal with its code;
//  4. on the source loop checks once more that the handoff still runs and
//     no blocked state holds, sends MapTransferNotice and leaves the map
//     (the state export keeps cooldowns as absolute times and the statuses
//     whose map change rule keeps them, ISS-271①);
//  5. joins the destination loop at the landing point with the MAP_CHANGE
//     snapshot, routes the character's commands there and has the new loop
//     load the asset view from the kernel (the source loop's view and
//     pending marks stay behind).
//
// A failure before the position is committed leaves the character where
// it is (EndHandoff tells it why). Once it is committed (step 3, or a
// teleport's own transaction) every failure first rolls the position back
// (handoff_rollback.go, ISS-273③) and only then leaves the character on
// the source map; a failed rollback takes it off every map.

// handoff runs one handoff from src.
func (s *Service) handoff(src *instance, r scene.ExitRequest) {
	ctx, cancel := s.handoffCtx(context.Background()) // the run's bound (handoff_bound.go)
	defer cancel()
	key := exitRunKey(src, r.ID)
	s.runBegin(r.Character, key)
	defer s.runEnd(r.Character, key, nil) // no end recorded: the character left src
	if r.RequestID == "" {
		r.RequestID = exitRequestID(src, r)
	}
	dst, ok := s.instances[r.Exit.Destination]
	switch {
	case r.Undo:
		s.fail(ctx, src, r, r.Committed, 0)
		return
	case !ok:
		s.fail(ctx, src, r, r.Committed, pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE)
		return
	}
	if ok, code := s.awaitAssets(ctx, src, r); !ok {
		s.fail(ctx, src, r, r.Committed, code)
		return
	}
	res, err := s.relocate(ctx, src, dst, r)
	if err != nil { // still unknown after the resends: possibly committed, rolled back
		s.fail(ctx, src, r, r.Committed || unknown(err), relocCode(err))
		return
	}
	s.cross(ctx, src, dst, r, res)
}

// endHandoff ends handoff r on src's loop; a zero code tells the player
// nothing. The end is recorded first: a refused hand-over is handed again
// when the loop asks (handoff_wait.go, ISS-395).
func (s *Service) endHandoff(src *instance, r scene.ExitRequest, code pb.ErrorCode) {
	c, id := r.Character, r.ID
	end := func(t zone.Tick) { src.sc.EndHandoff(t, c, id, code) }
	if id != 0 {
		s.runEnd(c, exitRunKey(src, id), end)
	}
	if err := src.z.Exec(end); err != nil {
		s.outcomeLost(context.Background(), "handoff end not queued", err, slog.Int64("character_id", int64(c)))
	}
}

// assetPoll is the source loop's answer to one poll.
type assetPoll struct {
	here    bool // the character is still there, alive and handing off
	pending int
	code    pb.ErrorCode // a blocked state holding once nothing is pending
	at      int64
}

// awaitAssets waits until c has no asset command in flight on src and no
// blocked state of the exit holds. ok false: give up with code (zero when
// the character died or left or the handoff was cancelled).
func (s *Service) awaitAssets(ctx context.Context, src *instance, r scene.ExitRequest) (bool, pb.ErrorCode) {
	deadline := int64(r.At + s.deps.Runtime.handoffWait)
	for {
		p, err := onLoop(ctx, src.z, func(t zone.Tick) assetPoll {
			live, code := src.sc.HandoffCheck(r)
			if !live {
				return assetPoll{}
			}
			return assetPoll{here: true, pending: src.sc.PendingAssets(r.Character), code: code, at: int64(t.At)}
		})
		switch {
		case err != nil:
			return false, port.CodeOf(err)
		case !p.here:
			return false, 0
		case p.pending == 0:
			return p.code == 0, p.code
		case p.at >= deadline:
			return false, pb.ErrorCode_ERROR_CODE_WORLD_BUSY
		}
	}
}

// relocate commits the position transaction (skipped without a
// Relocator), each send bounded by the same commit timeout and resent
// while its outcome is unknown (relocate_retry.go).
//
// A teleport's position was committed in its own transaction with the fee
// (r.Committed, P2-A15): no second transaction.
func (s *Service) relocate(ctx context.Context, src, dst *instance, r scene.ExitRequest) (port.RelocationResult, error) {
	if s.deps.Relocator == nil || r.Committed {
		return port.RelocationResult{}, nil
	}
	return s.settle(ctx, port.Relocation{Character: r.Character, RequestID: r.RequestID,
		Reason: transferReason(r), From: src.mapID, To: dst.mapID,
		PortalID: r.Exit.ID, PosXMM: int32(r.Exit.Arrival.X), PosYMM: int32(r.Exit.Arrival.Y)})
}

// leaveOut is what leaving the source map hands on; code is the blocked
// state that kept the character from leaving.
type leaveOut struct {
	st   port.CharacterState
	cr   carried
	ok   bool
	code pb.ErrorCode
}

// cross moves the character from src to dst (steps 4 and 5); the position
// is committed.
func (s *Service) cross(ctx context.Context, src, dst *instance, r scene.ExitRequest, res port.RelocationResult) {
	c := r.Character
	s.mu.Lock()
	p, ok := s.present[c]
	s.mu.Unlock()
	if !ok || p.in != src {
		// Logged out or moved by another path meanwhile: its own save and
		// position stand; a rollback now could overwrite a newer move.
		s.deps.Log.Warn(ctx, "handoff character gone before leaving", slog.Int64("character_id", int64(c)),
			slog.String("request_id", r.RequestID))
		return
	}
	o, err := onLoop(ctx, src.z, func(t zone.Tick) leaveOut { return s.leaveFor(t, src, r) })
	if err != nil || !o.ok {
		s.fail(ctx, src, r, true, o.code)
		return
	}
	s.unbindCharacter(c, src.z)
	st := o.st
	st.Map, st.PosXMM, st.PosYMM = dst.mapID, int32(r.Exit.Arrival.X), int32(r.Exit.Arrival.Y)
	a, err := s.arrive(ctx, dst, c, o.cr, st)
	if err != nil {
		s.rejoin(ctx, p, src, r, o, err)
		return
	}
	s.mu.Lock()
	p.in, p.entity = dst, a.id
	s.mu.Unlock()
	s.bindInstance(c, dst)
	// Arrived: the last steps get their own bound, past the run's.
	ctx, cancel := s.cleanupCtx(ctx)
	defer cancel()
	_ = s.save(ctx, st) // a failure is logged and counted; the periodic snapshot saves again
	if _, err := onLoop(ctx, dst.z, func(zone.Tick) struct{} { dst.sc.RefreshAssets(c, nil); return struct{}{} }); err != nil {
		s.deps.Log.Warn(ctx, "asset view load after handoff not run", slog.Int64("character_id", int64(c)),
			slog.String("error", err.Error()))
	}
	s.deps.Log.Info(ctx, "region exit handoff", slog.Int64("character_id", int64(c)), slog.String("from", string(src.mapID)),
		slog.String("to", string(dst.mapID)), slog.String("portal_id", r.Exit.ID), slog.Bool("first_arrival", res.FirstArrival))
}

// leaveFor takes the handing-off character off src (on src's loop) after
// the last precheck: the client hears MapTransferNotice first, then
// onlookers see it leave.
func (s *Service) leaveFor(t zone.Tick, src *instance, r scene.ExitRequest) leaveOut {
	live, code := src.sc.HandoffCheck(r)
	if !live || code != 0 {
		return leaveOut{code: code}
	}
	e, _ := src.sc.Entities().ByCharacter(r.Character)
	cr := carried{conn: e.Conn, profile: e.Profile, loadout: e.Skills, gm: e.GMSession}
	cr.loadout.Bar = slices.Clone(cr.loadout.Bar)
	if e.Conn != "" {
		_ = s.deps.Downlink.Send(e.Conn, port.Outbound{Envelope: &pb.Envelope{ServerTick: t.Seq,
			Payload: &pb.Envelope_MapTransferNotice{MapTransferNotice: &pb.MapTransferNotice{
				Reason: transferReason(r), TargetMapId: string(r.Exit.Destination)}}}})
	}
	st, ok := src.sc.Leave(t, r.Character, "", true)
	return leaveOut{st: st, cr: cr, ok: ok}
}

// transferReason is the handoff's MapTransferReason (a region exit unless
// the request names another).
func transferReason(r scene.ExitRequest) pb.MapTransferReason {
	if r.Reason == pb.MapTransferReason_MAP_TRANSFER_REASON_UNSPECIFIED {
		return pb.MapTransferReason_MAP_TRANSFER_REASON_REGION_EXIT
	}
	return r.Reason
}
