package skill

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// DefaultBar is the bar of a character of class with no saved loadout at
// node under manual (P2-A09, ISS-351): the longest prefix of the class's
// active skills unlocked at the node, in skill table order, that
// ValidateSlots accepts; nil when no prefix is accepted. The world fills
// a new character's bar with it on entering and the loadout domain starts
// a never-saved character's bar from it, so both see the same bar.
func DefaultBar(p Params, class build.ClassID, manual build.ManualID, node build.Node) []build.SkillID {
	var ids []build.SkillID
	for _, c := range p.Skills {
		if c.Owner == string(class) && c.Route != RouteBasic && c.UnlockNode <= node {
			ids = append(ids, c.SkillID)
		}
	}
	for n := len(ids); n > 0; n-- {
		lo := build.Loadout{Node: node, Class: class, Manual: manual, SkillBar: ids[:n]}
		if ValidateSlots(p, lo) == nil {
			return slices.Clone(ids[:n])
		}
	}
	return nil
}

// RemovedSkills are the skills of bar before that are not in the same slot
// of bar after (FitBar's result), in slot order; nil when none.
func RemovedSkills(before, after []build.SkillID) []build.SkillID {
	var out []build.SkillID
	for i, id := range before {
		if id != "" && (i >= len(after) || after[i] != id) {
			out = append(out, id)
		}
	}
	return out
}
