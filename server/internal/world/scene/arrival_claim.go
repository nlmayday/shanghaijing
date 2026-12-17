package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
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
// waypoints, so none is sent.

// staleMapIntent reports whether cmd is a move intent or stop of the old
// map that e's client has not left yet (dropped); a claim near e's
// position ends the wait.
func (s *Scene) staleMapIntent(cmd *port.Command, e *entity.Entity) bool {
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
		return true
	}
	if s.cfg.Guard != nil {
		tol := s.cfg.Guard.Correction
		if geom.Dist2(geom.Pt{X: int64(at.GetXMm()), Y: int64(at.GetYMm())}, e.Move.Pos()) > tol*tol {
			return true
		}
	}
	e.AwaitClaim = false
	return false
}
