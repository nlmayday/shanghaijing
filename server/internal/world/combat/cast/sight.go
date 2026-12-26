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
// hit is not checked again at the commit point, and monsters are not
// checked: the design gives neither a rule (ISS-358).
func sight(w World, e *entity.Entity, k skill.Contract, r Request, tgt entity.ID) pb.ErrorCode {
	if !k.LineOfSight || e.Kind != entity.Player {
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
