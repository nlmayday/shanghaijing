package cast

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// sight checks a player's line of sight at cast start (skills.line_of_sight;
// docs/architecture/combat-and-items.md §7 “距离与视线”; 总指挥 2026-12-26,
// ISS-358): a map blocker on the line from the caster to its resolved
// target (target skills) or to the ground point (ground skills) refuses
// the cast with SKILL_NO_LINE_OF_SIGHT. Units never block. Self, self-area
// and direction skills have no line to check, nor a cast on oneself. The
// hit is not checked again at the commit point. A monster is checked the
// same way for its ranged skills only (MonsterSight; 总指挥 2026-12-27).
func sight(w World, e *entity.Entity, k skill.Contract, r Request, tgt entity.ID) pb.ErrorCode {
	switch {
	case !k.LineOfSight:
		return 0
	case e.Kind == entity.Monster && !MonsterSight(k):
		return 0
	case e.Kind != entity.Player && e.Kind != entity.Monster:
		return 0
	}
	var to geom.Pt
	switch aimKinds[k.TargetRule] {
	case pb.SkillAimKind_SKILL_AIM_KIND_TARGET:
		t, ok := w.Entity(tgt)
		if !ok || t == e {
			return 0
		}
		to = t.Move.Pos()
	case pb.SkillAimKind_SKILL_AIM_KIND_GROUND:
		to = r.Point
	default:
		return 0
	}
	if w.SightBlocked(e.Move.Pos(), to) {
		return pb.ErrorCode_ERROR_CODE_SKILL_NO_LINE_OF_SIGHT
	}
	return 0
}

// MonsterSight reports a monster skill the line-of-sight rule applies to
// (总指挥 2026-12-27, ISS-358): line_of_sight true and ranged. The skill
// table has no melee/ranged field, so "ranged" is read from how the skill
// reaches its target: a target skill that flies (collision PROJECTILE, the
// same criterion the schema uses for projectile behaviour, ISS-137 — the
// N02 ranged basic attacks and ranged signatures) or a ground skill (it
// lands at a point away from the caster). A target skill that does not
// fly (collision NONE: the N01 melee basic attacks) is melee and is not
// checked; self, self-area and direction skills have no line to check,
// as for players.
func MonsterSight(k skill.Contract) bool {
	if !k.LineOfSight {
		return false
	}
	switch aimKinds[k.TargetRule] {
	case pb.SkillAimKind_SKILL_AIM_KIND_TARGET:
		return k.Collision == collisionProjectile
	case pb.SkillAimKind_SKILL_AIM_KIND_GROUND:
		return true
	}
	return false
}
