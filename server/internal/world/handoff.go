package world

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Region exit handoff (P2-A14; 05_technology/02 §1.1 failure 4). The
// source loop detects the player walking into an exit and marks the
// handoff (scene.Exit); this goroutine then, outside every loop:
//
//  1. checks the destination map runs here (else WORLD_MAP_UNAVAILABLE);
//  2. waits, polling the source loop once a tick, until the character has
//     no asset command in flight, at most asset_tx.commit_timeout_ms from
//     the entry (else WORLD_BUSY: the character stays and may walk in
//     again);
//  3. commits the position transaction (port.Relocator, P2-S04: new map,
//     landing point, first arrival) and stops on its refusal with its code;
//  4. on the source loop sends MapTransferNotice and leaves the map (the
//     state export keeps cooldowns as absolute times and the statuses whose
//     map change rule keeps them, ISS-271①);
//  5. joins the destination loop at the landing point with the MAP_CHANGE
//     snapshot, routes the character's commands there and has the new loop
//     load the asset view from the kernel (the source loop's view and
//     pending marks stay behind).
//
// A failure before step 4 leaves the character where it is (EndHandoff
// tells it why); a failed join puts it back on the source map.

// handoff runs one handoff from src.
func (s *Service) handoff(src *instance, r scene.ExitRequest) {
	ctx := context.Background()
	dst, ok := s.instances[r.Exit.Destination]
	if !ok {
		s.endHandoff(src, r.Character, pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE)
		return
	}
	if ok, code := s.awaitAssets(ctx, src, r); !ok {
		s.endHandoff(src, r.Character, code)
		return
	}
	res, err := s.relocate(ctx, src, dst, r)
	if err != nil {
		s.endHandoff(src, r.Character, port.CodeOf(err))
		return
	}
	s.cross(ctx, src, dst, r, res)
}

// endHandoff ends a failed handoff on src's loop; a zero code tells the
// player nothing.
func (s *Service) endHandoff(src *instance, c port.CharacterID, code pb.ErrorCode) {
	if err := src.z.Exec(func(t zone.Tick) { src.sc.EndHandoff(t, c, code) }); err != nil {
		s.deps.Log.Warn(context.Background(), "handoff end not queued", slog.Int64("character_id", int64(c)),
			slog.String("error", err.Error()))
	}
}

// assetPoll is the source loop's answer to one poll.
type assetPoll struct {
	here    bool // the character is still there, alive and handing off
	pending int
	at      int64
}

// awaitAssets waits until c has no asset command in flight on src. ok
// false: give up with code (zero when the character died or left).
func (s *Service) awaitAssets(ctx context.Context, src *instance, r scene.ExitRequest) (bool, pb.ErrorCode) {
	deadline := int64(r.At + s.deps.Runtime.handoffWait)
	for {
		p, err := onLoop(ctx, src.z, func(t zone.Tick) assetPoll {
			e, ok := src.sc.Entities().ByCharacter(r.Character)
			if !ok || !e.Alive || !e.Handoff {
				return assetPoll{}
			}
			return assetPoll{here: true, pending: src.sc.PendingAssets(r.Character), at: int64(t.At)}
		})
		switch {
		case err != nil:
			return false, port.CodeOf(err)
		case !p.here:
			return false, 0
		case p.pending == 0:
			return true, 0
		case p.at >= deadline:
			return false, pb.ErrorCode_ERROR_CODE_WORLD_BUSY
		}
	}
}

// relocate commits the position transaction (skipped without a
// Relocator), bounded by the same commit timeout.
//
// A teleport's position was committed in its own transaction with the fee
// (r.Committed, P2-A15): no second transaction.
func (s *Service) relocate(ctx context.Context, src, dst *instance, r scene.ExitRequest) (port.RelocationResult, error) {
	if s.deps.Relocator == nil || r.Committed {
		return port.RelocationResult{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	return s.deps.Relocator.Relocate(ctx, port.Relocation{Character: r.Character,
		RequestID: fmt.Sprintf("handoff:%s:%d:%d", src.id, r.Character, r.Tick),
		Reason:    transferReason(r), From: src.mapID, To: dst.mapID,
		PortalID: r.Exit.ID, PosXMM: int32(r.Exit.Arrival.X), PosYMM: int32(r.Exit.Arrival.Y)})
}

// leaveOut is what leaving the source map hands on.
type leaveOut struct {
	st port.CharacterState
	cr carried
	ok bool
}

// cross moves the character from src to dst (steps 4 and 5).
func (s *Service) cross(ctx context.Context, src, dst *instance, r scene.ExitRequest, res port.RelocationResult) {
	c := r.Character
	s.mu.Lock()
	p, ok := s.present[c]
	s.mu.Unlock()
	if !ok || p.in != src {
		return
	}
	o, err := onLoop(ctx, src.z, func(t zone.Tick) leaveOut { return s.leaveFor(t, src, r) })
	if err != nil || !o.ok {
		s.endHandoff(src, c, 0)
		return
	}
	s.unbindCharacter(c, src.z)
	st := o.st
	st.Map, st.PosXMM, st.PosYMM = dst.mapID, int32(r.Exit.Arrival.X), int32(r.Exit.Arrival.Y)
	a, err := s.arrive(ctx, dst, c, o.cr, st)
	if err != nil {
		s.rejoin(ctx, p, src, c, o, err)
		return
	}
	s.mu.Lock()
	p.in, p.entity = dst, a.id
	s.mu.Unlock()
	s.bindInstance(c, dst)
	_ = s.save(ctx, st) // a failure is logged and counted; the periodic snapshot saves again
	if _, err := onLoop(ctx, dst.z, func(zone.Tick) struct{} { dst.sc.RefreshAssets(c, nil); return struct{}{} }); err != nil {
		s.deps.Log.Warn(ctx, "asset view load after handoff not run", slog.Int64("character_id", int64(c)),
			slog.String("error", err.Error()))
	}
	s.deps.Log.Info(ctx, "region exit handoff", slog.Int64("character_id", int64(c)), slog.String("from", string(src.mapID)),
		slog.String("to", string(dst.mapID)), slog.String("portal_id", r.Exit.ID), slog.Bool("first_arrival", res.FirstArrival))
}

// leaveFor takes the handing-off character off src (on src's loop): the
// client hears MapTransferNotice first, then onlookers see it leave.
func (s *Service) leaveFor(t zone.Tick, src *instance, r scene.ExitRequest) leaveOut {
	e, ok := src.sc.Entities().ByCharacter(r.Character)
	if !ok || !e.Alive || !e.Handoff {
		return leaveOut{}
	}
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

// rejoin puts a character whose join on the destination failed back on
// src with the state it left with, and tells it the handoff failed.
func (s *Service) rejoin(ctx context.Context, p *presence, src *instance, c port.CharacterID, o leaveOut, cause error) {
	s.deps.Log.Error(ctx, "region exit join failed", slog.Int64("character_id", int64(c)), slog.String("error", cause.Error()))
	a, err := s.arrive(ctx, src, c, o.cr, o.st)
	if err != nil {
		s.deps.Log.Error(ctx, "region exit rejoin failed", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
		return
	}
	s.mu.Lock()
	p.entity = a.id
	s.mu.Unlock()
	s.bindInstance(c, src)
	s.endHandoff(src, c, port.CodeOf(cause))
}
