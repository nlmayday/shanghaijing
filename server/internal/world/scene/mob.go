package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

var _ ai.Host = (*Scene)(nil)

// now is the current tick.
func (s *Scene) now() zone.Tick { return zone.Tick{Seq: s.tick, At: s.at} }

// SkillRange implements ai.Host.
func (s *Scene) SkillRange(id build.SkillID) (num.Millimetres, bool) {
	if s.cfg.Skills == nil {
		return 0, false
	}
	en, ok := s.cfg.Skills.Book().Entry(id)
	if !ok {
		return 0, false
	}
	return en.Contract.Range, true
}

// Cast implements ai.Host: a monster's skill goes through the same cast
// state machine as a player's (P1-A09), and onlookers see it start.
func (s *Scene) Cast(e *entity.Entity, id build.SkillID, target entity.ID) bool {
	if s.cfg.Skills == nil {
		return false
	}
	if s.cfg.Skills.Submit(s, e, cast.Request{Skill: id, Target: target}, s.at) != 0 {
		return false
	}
	s.Emit(s.now(), wsync.Event{Subject: e.ID,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: wsync.CastStarted(e, s.at, false)}}})
	return true
}

// Abort implements ai.Host.
func (s *Scene) Abort(e *entity.Entity) {
	if s.cfg.Skills == nil {
		return
	}
	if o, ok := s.cfg.Skills.Abort(e); ok {
		s.resolved(s.now(), e, o)
	}
}

// Engaged implements ai.Host: entering a monster's threat table puts the
// player in combat (05 §2.2).
func (s *Scene) Engaged(monster, player *entity.Entity) { s.engage(s.now(), player, monster) }

// mobs is the AI phase.
func (s *Scene) mobs() {
	if s.cfg.AI != nil {
		s.cfg.AI.Step(s, s.at)
	}
}

// threat hands a hit's effective HP damage on a monster to the AI.
func (s *Scene) threat(attacker, target *entity.Entity, hpDamage int64) {
	if s.cfg.AI != nil && target.Kind == entity.Monster {
		s.cfg.AI.Hit(s, target, attacker, hpDamage, s.at)
	}
}
