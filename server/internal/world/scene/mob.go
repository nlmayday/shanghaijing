package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

var _ ai.Host = (*Scene)(nil)

// now is the current tick.
func (s *Scene) now() zone.Tick { return zone.Tick{Seq: s.tick, At: s.at} }

// SkillInfo implements ai.Host: the skill's reach (range_m; a
// self-centred area skill without one reaches its radius), whether the
// cast machine checks its line of sight, and its AI choice fields.
func (s *Scene) SkillInfo(id build.SkillID) (ai.SkillInfo, bool) {
	if s.cfg.Skills == nil {
		return ai.SkillInfo{}, false
	}
	en, ok := s.cfg.Skills.Book().Entry(id)
	if !ok {
		return ai.SkillInfo{}, false
	}
	k := en.Contract
	r := k.Range
	if r == 0 && en.Display.GetAimKind() == pb.SkillAimKind_SKILL_AIM_KIND_SELF {
		r = k.Radius
	}
	return ai.SkillInfo{Range: r, Priority: en.AI.Priority, Weight: en.AI.Weight, Phase: en.AI.Phase,
		Sight: cast.MonsterSight(k)}, true
}

// Cast implements ai.Host: a monster's skill goes through the same cast
// state machine as a player's (P1-A09), and onlookers see it start. A
// directional skill faces the target and a ground skill aims at its feet.
func (s *Scene) Cast(e *entity.Entity, id build.SkillID, target entity.ID) pb.ErrorCode {
	if s.cfg.Skills == nil {
		return pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	r := cast.Request{Skill: id, Target: target}
	if en, ok := s.cfg.Skills.Book().Entry(id); ok {
		if t, ok := s.Entity(target); ok {
			switch en.Display.GetAimKind() {
			case pb.SkillAimKind_SKILL_AIM_KIND_DIRECTION:
				r.Facing, r.HasFacing = combat.FacingTo(e.Move.Pos(), t.Move.Pos()), true
			case pb.SkillAimKind_SKILL_AIM_KIND_GROUND:
				r.Point, r.HasPoint = t.Move.Pos(), true
			}
		}
	}
	if code := s.cfg.Skills.Submit(s, e, r, s.at); code != 0 {
		return code
	}
	s.Emit(s.now(), wsync.Event{Subject: e.ID,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: wsync.CastStarted(e, s.at, false)}}})
	s.tutorialWindup(e, id, target)
	return 0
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
	s.affixAuras()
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
