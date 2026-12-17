package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Move intents after a map change (dev host 2026-12-17, gate_sh_qh): the
// client replaces its world view only after it loaded the new map's bake,
// and until then its old view keeps resending the click-to-move path of
// the old map (old waypoints, old reported_position). On the new map those
// coordinates mean other places: executed, they walked the character
// across w01 to the town gate's coordinates, and the save kept it there.
//
// So a player joined with a MAP_CHANGE snapshot (region exit, teleport,
// recall, instance move) has its move intents and stops dropped — no
// motion, no correction, no budget, no sequence — until one claims a
// position within client_correction_m of where the server holds it: the
// rebuilt view starts from the snapshot's self position. A correction to
// the old view would only make it claim from the arrival with the old
// waypoints, so none is sent at once. A client that never claims (an old
// client, a lost TELEPORT correction, a bug) would stay out of sync for
// good, so claimDropped resends the position once per ClaimResync window.
//
// A placement on the same map (recall, respawn, a teleport to this map, a
// GM move) has the same in-flight problem for up to a round trip: the
// client keeps resending its click from where it predicted itself before
// the TELEPORT correction or RespawnResult reached it, and executing that
// would walk the player away from the point it was put on. placeClaimed
// seals those the same way; the client claims from the placed point once
// it applied the placement. Ordinary corrections (DRIFT, BUDGET, BLOCKED,
// ACTION_LOCKED, ...) and skill displacements do not seal.

// ClaimResync is when a player whose arrival claim is pending gets its
// authoritative position again (WORLD-RUNTIME-V1
// world_runtime.claim_resync_drops, claim_resync_ms): after Drops dropped
// intents or After milliseconds since the window opened, whichever comes
// first, once per window. Zero fields never fire.
type ClaimResync struct {
	Drops int64
	After num.Millis
}

// placeClaimed puts e at p on the server's initiative (Place) and, for a
// player, drops its move intents until its client claims from p.
func (s *Scene) placeClaimed(e *entity.Entity, p geom.Pt) {
	s.Place(e, p)
	if e.Kind == entity.Player {
		e.AwaitClaim, e.ClaimFrom, e.ClaimDrops = true, s.at, 0
	}
}

// staleMapIntent reports whether cmd is a move intent or stop of the old
// map that e's client has not left yet (dropped); a claim near e's
// position ends the wait.
func (s *Scene) staleMapIntent(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	if !e.AwaitClaim {
		return false
	}
	var at *pb.Vec2
	switch p := cmd.Envelope.GetPayload().(type) {
	case *pb.Envelope_MoveIntent:
		at = p.MoveIntent.GetReportedPosition()
	case *pb.Envelope_MoveStop:
		at = p.MoveStop.GetReportedPosition()
	default:
		return false
	}
	if at == nil {
		s.claimDropped(t, e)
		return true
	}
	if s.cfg.Guard != nil {
		tol := s.cfg.Guard.Correction
		if geom.Dist2(geom.Pt{X: int64(at.GetXMm()), Y: int64(at.GetYMm())}, e.Move.Pos()) > tol*tol {
			s.claimDropped(t, e)
			return true
		}
	}
	e.AwaitClaim, e.ClaimDrops = false, 0
	return false
}

// claimDropped counts an intent dropped while e's claim is pending and,
// once the window reaches ClaimResync's drop count or age, resends e's
// authoritative position with a TELEPORT correction (the client snaps to it
// and claims from there) and opens the next window. The claim stays: only
// a report near the position ends it. Below the thresholds this allocates
// nothing.
func (s *Scene) claimDropped(t zone.Tick, e *entity.Entity) {
	rs := s.cfg.ClaimResync
	if rs.Drops <= 0 && rs.After <= 0 {
		return
	}
	e.ClaimDrops++
	if (rs.Drops <= 0 || e.ClaimDrops < rs.Drops) && (rs.After <= 0 || t.At-e.ClaimFrom < rs.After) {
		return
	}
	e.ClaimFrom, e.ClaimDrops = t.At, 0
	p := e.Move.Pos()
	s.gmCorr = append(s.gmCorr, wsync.Correction{Entity: e.ID, Msg: &pb.PositionCorrection{
		Position: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}, Facing: &pb.Direction{AngleMdeg: e.Move.Facing()},
		Reason: pb.CorrectionReason_CORRECTION_REASON_TELEPORT, LastAcceptedSeq: e.Move.LastAccepted(), ServerTick: t.Seq}})
}
