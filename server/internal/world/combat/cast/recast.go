package cast

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// HandlerReturnPoint is the handler key of a return point effect (乘风返影
// wly_f2_return_point): the skill opens a recast window as long as that
// row's duration_ms, and its second stage is the same skill recast (P2-C12;
// the recast behaviour itself is P2-F04's).
const HandlerReturnPoint = "return_point"

// recastOf is the SkillDisplay.recast of entry e (P2-C12): a skill applying
// a return point effect is recast as itself within that row's duration;
// any other skill has a single stage (nil).
func recastOf(e *Entry, effects map[string]*EffectDef) *pb.SkillRecast {
	for _, id := range e.Effects {
		d, ok := effects[id]
		if !ok || d.Handler != HandlerReturnPoint || d.Duration <= 0 {
			continue
		}
		return &pb.SkillRecast{WindowMs: uint32(d.Duration), Stage2SkillId: e.Display.GetSkillId(),
			Stage2TargetRule: e.Display.GetTargetRule(), Stage2AimKind: e.Display.GetAimKind(),
			Stage2RangeMm: e.Display.GetRangeMm()}
	}
	return nil
}

// conditionsOf are the SkillDisplay.conditions of skill id for e (P2-C12,
// display only): every resource of e's mechanics (manual and node) whose
// consume rule for id is required, with its holder, status, at least one
// stack and the status's category. The server still judges (ready).
func (m *Machine) conditionsOf(e *entity.Entity, id build.SkillID) []*pb.SkillCondition {
	var out []*pb.SkillCondition
	mech := m.book.Mechanics(m.Manual(e), e.Skills.Node)
	for _, d := range mech.Resources {
		for _, cr := range d.Consumes {
			if cr.Skill != id || !cr.Require {
				continue
			}
			holder := pb.SkillConditionHolder_SKILL_CONDITION_HOLDER_SELF
			if d.OnTarget {
				holder = pb.SkillConditionHolder_SKILL_CONDITION_HOLDER_TARGET
			}
			out = append(out, &pb.SkillCondition{Holder: holder, StatusId: d.Status,
				MinStacks: uint32(max(cr.MinStacks, 1)), Category: m.categoryOf(d.Status)})
		}
	}
	return out
}

// categoryOf is the wire category of a status (UNSPECIFIED when unknown).
func (m *Machine) categoryOf(status string) pb.StatusCategory {
	sd, err := combat.LookupStatus(m.book.combat, status)
	if err != nil {
		return pb.StatusCategory_STATUS_CATEGORY_UNSPECIFIED
	}
	return pb.StatusCategory(pb.StatusCategory_value["STATUS_CATEGORY_"+string(sd.Category)])
}
