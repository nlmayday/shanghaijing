package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Private test range rules (P1-A19): a death there costs nothing. Kills
// grant nothing either: P1 has no drop or cultivation pipeline, and the
// one P2 adds must skip scenes whose TestRange is set (TR-32).

// resetDummies stands up, at the start of the death phase, every training
// dummy that died on an earlier tick: full HP where it stood, onlookers
// get EntityRespawned. In a test range that is every dummy; elsewhere only
// dev training spot dummies (Revives).
func (s *Scene) resetDummies(t zone.Tick) {
	for _, e := range s.ents.All() {
		if e.Kind != entity.Dummy || e.Life != entity.LifeDeathCommitted || e.Death.At >= t.At {
			continue
		}
		if !s.cfg.ResetDummies && !e.Revives {
			continue
		}
		hpMax, _ := e.Stats.Get(attr.StatHPMax)
		mpMax, _ := e.Stats.Get(attr.StatMPMax)
		if err := death.Revive(e, hpMax, mpMax); err != nil {
			s.deathErrs++
			continue
		}
		p := e.Move.Pos()
		s.Emit(t, wsync.Event{Subject: e.ID, SeenOnly: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_EntityRespawned{
			EntityRespawned: &pb.EntityRespawned{EntityId: uint64(e.ID), Position: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)},
				Facing: &pb.Direction{AngleMdeg: e.Move.Facing()}, Hp: e.Combat.HP, HpMax: hpMax}}}})
	}
}

// respawnInRange brings a RESPAWNABLE player of a test range back where it
// fell with full HP and MP.
func (s *Scene) respawnInRange(t zone.Tick, cmd *port.Command, e *entity.Entity) pb.ErrorCode {
	hpMax, _ := e.Stats.Get(attr.StatHPMax)
	mpMax, _ := e.Stats.Get(attr.StatMPMax)
	if err := death.Revive(e, hpMax, mpMax); err != nil {
		s.deathErrs++
		return pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	s.revived(t, cmd, e, e.Move.Pos(), hpMax, mpMax)
	return 0
}
