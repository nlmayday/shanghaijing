// Package scene is a map's world state driven by its zone loop (P1-A03):
// the entity table, move intents from commands and the movement phase.
// Later tasks add their phases here (timeline A09, effects A11, AI A13,
// death A15, sync A07). Every method runs on the map loop.
package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// MoveReport is the outcome of one move intent in the current tick, for
// the correction downlink (A05, A07).
type MoveReport struct {
	Character port.CharacterID
	Entity    entity.ID
	Result    move.Result
}

// Scene implements zone.Stepper.
type Scene struct {
	ents    *entity.Table
	terrain move.Terrain
	reports []MoveReport
	tick    uint64
	wps     []geom.Pt // reused polyline buffer
}

var _ zone.Stepper = (*Scene)(nil)

// New returns a scene over terrain with an empty entity table.
func New(terrain move.Terrain) *Scene {
	return &Scene{ents: entity.NewTable(), terrain: terrain}
}

// Entities is the scene's entity table.
func (s *Scene) Entities() *entity.Table { return s.ents }

// Reports are the move outcomes of the latest tick. The slice is reused
// by the next tick.
func (s *Scene) Reports() []MoveReport { return s.reports }

// begin resets per-tick output when t is a new tick.
func (s *Scene) begin(t zone.Tick) {
	if t.Seq != s.tick {
		s.tick = t.Seq
		s.reports = s.reports[:0]
	}
}

// Command implements zone.Stepper: move intents of the sending character's
// entity. Commands from characters not in this map are ignored.
func (s *Scene) Command(t zone.Tick, cmd *port.Command) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(cmd.Character)
	if !ok {
		return
	}
	var r move.Result
	switch p := cmd.Envelope.GetPayload().(type) {
	case *pb.Envelope_MoveIntent:
		if p.MoveIntent.GetMode() == nil {
			return // neither direction nor path: malformed, dropped
		}
		r = s.intent(e, p.MoveIntent)
	case *pb.Envelope_MoveStop:
		r = e.Move.Stop(p.MoveStop.GetSeq(), p.MoveStop.GetFacing().GetAngleMdeg())
	default:
		return
	}
	s.reports = append(s.reports, MoveReport{Character: cmd.Character, Entity: e.ID, Result: r})
}

func (s *Scene) intent(e *entity.Entity, in *pb.MoveIntent) move.Result {
	if path := in.GetPath(); path != nil {
		s.wps = s.wps[:0]
		for _, w := range path.GetWaypoints() {
			s.wps = append(s.wps, geom.Pt{X: int64(w.GetXMm()), Y: int64(w.GetYMm())})
		}
		return e.Move.Path(in.GetSeq(), s.wps, s.terrain, e.Lock())
	}
	return e.Move.Direction(in.GetSeq(), in.GetDirection().GetAngleMdeg(), e.Lock())
}

// Phase implements zone.Stepper. P1-A03 fills the movement phase: every
// entity advances to the tick's time at its authoritative speed, in ID
// order.
func (s *Scene) Phase(t zone.Tick, p zone.Phase) {
	s.begin(t)
	if p != zone.PhaseMovement {
		return
	}
	for _, e := range s.ents.All() {
		e.Move.Step(t.At, e.Speed(), s.terrain, e.Lock())
	}
}
