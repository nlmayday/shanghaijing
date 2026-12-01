package resolve

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// ShieldDetail is the record of one shield settlement (rule D2): the
// combat.ResolveShield input and result (steps, panel versions, formula
// version, config hash). Shields draw no random numbers; EventID is the
// cast's root event (0 outside a cast).
type ShieldDetail struct {
	EventID        uint64
	Source, Target entity.ID
	Skill          build.SkillID
	Effect         string
	In             combat.ShieldInput
	Result         combat.ShieldResult
}

// Clone returns a copy that owns its step slice.
func (d ShieldDetail) Clone() ShieldDetail {
	d.Result.Steps = slices.Clone(d.Result.Steps)
	return d
}
