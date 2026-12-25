package cast

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// BasicInterval is e's current basic attack interval for the basic attack
// contract k (skill.BasicInterval over e's attack speed, 05 §10.4).
func (m *Machine) BasicInterval(e *entity.Entity, k skill.Contract) num.Millis {
	return skill.BasicInterval(m.book.skill, k.Cooldown, num.BPS(stat(e, attr.StatAttackSpeed)), 0)
}

// ReadyAt is when a submission of skill id by e could pass the action and
// cooldown checks: the end of e's cast in progress and the skill's cooldown
// (the attack interval for the basic attack), the later of the two (the
// input buffer, P1-S07). ok is false for an unknown skill or an action
// locked by a control state, which no waiting cures.
func (m *Machine) ReadyAt(e *entity.Entity, id build.SkillID, now num.Millis) (num.Millis, bool) {
	en, ok := m.book.Entry(id)
	if !ok || e.Action == entity.ActionLocked || controlled(e, en) {
		return 0, false
	}
	at := now
	switch {
	case e.Cast.Active && e.Cast.Basic && !en.Basic:
		at = max(at, e.Cast.CommitAt()) // a skill cuts the basic attack's recovery (DEC-2026-150)
	case e.Cast.Active:
		at = max(at, e.Cast.EndAt())
	}
	if en.Basic {
		return max(at, e.BasicReady), true
	}
	if cd, ok := e.Combat.CooldownOf(string(id)); ok {
		at = max(at, cd.ReadyAt)
	}
	return at, true
}

// AutoTarget checks target for e's auto attack as Submit's target rule
// checks a basic attack, the range aside (out of range only pauses it):
// 0, SKILL_INVALID_TARGET or WORLD_ENTITY_DEAD.
func (m *Machine) AutoTarget(w World, e *entity.Entity, target entity.ID) pb.ErrorCode {
	if !e.Alive {
		return pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD
	}
	t, ok := w.Entity(target)
	if !ok || !hit.Hostile(e, t) || w.InSafeZone(t.Move.Pos()) {
		return pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET
	}
	return 0
}

// cutsRecovery reports a submission of en that may start during e's basic
// attack recovery and cut it short (DEC-2026-150): another skill, the
// basic attack past its commit point, and no control lock.
func cutsRecovery(e *entity.Entity, en *Entry) bool {
	return !en.Basic && e.Cast.Active && e.Cast.Basic && e.Cast.State.Committed && e.Action == entity.ActionCasting
}

// TakeCut returns the basic attack whose recovery the latest successful
// Submit cut short, once; the scene announces its end before the new cast.
func (m *Machine) TakeCut() (Outcome, bool) {
	if !m.hasCut {
		return Outcome{}, false
	}
	o := m.cut
	m.cut, m.hasCut = Outcome{}, false
	return o, true
}

// Release ends e's basic attack in progress because the player moved
// (P1-S07): during the windup it is cancelled with nothing spent (the
// attack interval stays used), during the recovery it ends early as
// committed (its hit already landed). Other casts are not released.
func (m *Machine) Release(e *entity.Entity) (Outcome, bool) {
	if !e.Cast.Active || !e.Cast.Basic {
		return Outcome{}, false
	}
	out := Outcome{End: true, Result: pb.CastOutcome_CAST_OUTCOME_CANCELLED}
	if e.Cast.State.Committed {
		out.Result = pb.CastOutcome_CAST_OUTCOME_COMMITTED
	}
	m.finish(e, &out)
	return out, true
}
