package skill

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Bars by slot (P2-A09; 02_requirements/04 §2.2, §2.4). A player's bar is
// kept in slot order with empty slots as "" (SkillLoadoutSet,
// SelfState.equipped_skill_ids); the rules on its skills are ValidateBar's.

// SlotCount is the number of class active slots unlocked at node.
func SlotCount(p Params, node build.Node) int {
	n := 0
	for _, at := range p.SlotUnlockNodes {
		if node >= at {
			n++
		}
	}
	return n
}

// ValidateSlots checks a bar given by slot: no more slots than the class
// has, a skill only in a slot unlocked at the node (a locked slot may be
// given empty), and the skills, empty slots left out, pass ValidateBar.
func ValidateSlots(p Params, lo build.Loadout) error {
	if len(lo.SkillBar) > len(p.SlotUnlockNodes) {
		return violation(ViolationSlotLocked, "", 0, "%d slots given, the class has %d", len(lo.SkillBar), len(p.SlotUnlockNodes))
	}
	n := SlotCount(p, lo.Node)
	for i, id := range lo.SkillBar {
		if id != "" && i >= n {
			return violation(ViolationSlotLocked, "", slotNode(p, i), "slot %d is locked at node %d", i+1, lo.Node)
		}
	}
	lo.SkillBar = Skills(lo.SkillBar)
	return ValidateBar(p, lo)
}

// Skills are the skills of a bar given by slot, empty slots left out.
func Skills(bar []build.SkillID) []build.SkillID {
	out := make([]build.SkillID, 0, len(bar))
	for _, id := range bar {
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

// TrimSlots drops the trailing empty slots of a bar (a copy).
func TrimSlots(bar []build.SkillID) []build.SkillID {
	n := len(bar)
	for n > 0 && bar[n-1] == "" {
		n--
	}
	if n == 0 {
		return nil
	}
	return slices.Clone(bar[:n])
}

// FitBar keeps, slot by slot, the skills of lo's bar the bar rules accept
// under lo's manual and node, in slot order; a skill they refuse leaves its
// slot empty. Trailing empty slots are dropped. A manual switch fits the
// bar this way, so it never needs another command.
func FitBar(p Params, lo build.Loadout) []build.SkillID {
	n := min(len(lo.SkillBar), SlotCount(p, lo.Node))
	out := make([]build.SkillID, n)
	for i, id := range lo.SkillBar[:n] {
		if id == "" {
			continue
		}
		out[i] = id
		try := build.Loadout{Node: lo.Node, Class: lo.Class, Manual: lo.Manual, SkillBar: Skills(out)}
		if ValidateBar(p, try) != nil {
			out[i] = ""
		}
	}
	return TrimSlots(out)
}

// Find is the contract of skill id in the skill table.
func Find(p Params, id build.SkillID) (Contract, bool) { return p.skill(id) }

// ManualUnlockNode is the node a character of class may first take manual
// m up (the manual trial, 04 §2.2: the lowest unlock node of the manual's
// skills); false when m is not a manual of the class.
func ManualUnlockNode(p Params, class build.ClassID, m build.ManualID) (build.Node, bool) {
	var node build.Node
	found := false
	for _, c := range p.Skills {
		if c.Owner != string(class) || c.Route != string(m) {
			continue
		}
		if !found || c.UnlockNode < node {
			node = c.UnlockNode
		}
		found = true
	}
	return node, found
}
