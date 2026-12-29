package sim

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// G1Setup is the kill-time cell's G1 player of a class at a node (23 §6,
// the standard build of 10 §2) in the pieces a test range can set: the
// manual and bar, and the ruler equipment as the fixed sources the sim
// wears. Panel is the sim player's whole combat panel, to compare with.
type G1Setup struct {
	Manual build.ManualID
	Bar    []build.SkillID
	Ruler  []attr.Source
	Panel  attr.Panel
}

// G1RangeSetup is the G1 player the P2-A10 elite fights use (EliteFights,
// ttkCombatants with loadG1) for class at node: the class's first manual
// from the kill-time regression input.
func G1RangeSetup(e *CombatEnv, class build.ClassID, node build.Node) (G1Setup, error) {
	if e.ttkErr != nil {
		return G1Setup{}, e.ttkErr
	}
	var c *ttkClass
	for i := range e.ttk.Classes {
		if e.ttk.Classes[i].Class == class {
			c = &e.ttk.Classes[i]
		}
	}
	if c == nil {
		return G1Setup{}, fmt.Errorf("sim: class %s is not in the kill-time regression", class)
	}
	cs, err := e.ttkCombatants(ttkCell{Node: node, Loadout: loadG1, Tier: e.ttk.Tiers[0], Class: *c})
	if err != nil {
		return G1Setup{}, fmt.Errorf("sim: G1 %s at node %d: %w", class, node, err)
	}
	mk := e.Kit.Manuals[c.Manual]
	kit := bodyKit{e: e, node: node, class: class, role: mk.Role, band: bandG1, end: endMid}
	ruler, err := kit.Equipment(build.EquipmentInstance{Slot: rulerSlot})
	if err != nil {
		return G1Setup{}, fmt.Errorf("sim: G1 ruler of %s at node %d: %w", class, node, err)
	}
	return G1Setup{Manual: c.Manual, Bar: cs[0].Loadout.SkillBar, Ruler: ruler, Panel: cs[0].Panel}, nil
}
