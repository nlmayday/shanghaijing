package cast

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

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
