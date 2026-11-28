package matrix

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// BKit is the production SourceKit over the B-line formula packages:
// realm (bare body, anchors), item (instance sources, sets), soul
// (passives, abilities), the enhancement bonus table and the skill table.
type BKit struct {
	Realm   realm.Params
	Item    item.Params
	Enhance []num.BPS // cumulative enhancement bonus by level (07 §11)
	Souls   soul.Params
	Skills  skill.Params
	Basics  map[build.ClassID]build.SkillID
	// Manuals holds each manual's sect mechanics (timeline.Mechanics,
	// 02_requirements/04 §5.3–§8.3); every assembled manual needs a row,
	// an empty one for manuals without resource mechanics.
	Manuals map[build.ManualID]timeline.Mechanics
}

// Anchors implements SourceKit.
func (k BKit) Anchors(node build.Node) (attr.NodeAnchors, error) { return realm.Anchors(k.Realm, node) }

// Naked implements SourceKit.
func (k BKit) Naked(node build.Node, class build.ClassID) ([]attr.Source, error) {
	return realm.NakedSources(k.Realm, node, class)
}

// Equipment implements SourceKit.
func (k BKit) Equipment(inst build.EquipmentInstance) ([]attr.Source, error) {
	if inst.EnhanceLevel < 0 || inst.EnhanceLevel >= len(k.Enhance) {
		return nil, fmt.Errorf("%w: enhance level +%d", ErrInvalid, inst.EnhanceLevel)
	}
	return item.InstanceSources(k.Item, inst, k.Enhance[inst.EnhanceLevel])
}

// Sets implements SourceKit.
func (k BKit) Sets(equipped []build.EquipmentInstance) ([]attr.Source, []combat.Trigger, error) {
	r, err := item.SetEffects(k.Item, equipped)
	if err != nil {
		return nil, nil, err
	}
	return r.Sources, r.Triggers, nil
}

// Soul implements SourceKit.
func (k BKit) Soul(inst build.SoulInstance, wearer attr.NodeAnchors) (SoulParts, error) {
	src, err := soul.PassiveSources(k.Souls, inst, wearer)
	if err != nil {
		return SoulParts{}, err
	}
	c, err := soul.AbilityContract(k.Souls, inst)
	if err != nil {
		return SoulParts{}, err
	}
	tr, err := soul.Triggers(k.Souls, inst)
	return SoulParts{Sources: src, Ability: c, Triggers: tr}, err
}

// Skill implements SourceKit.
func (k BKit) Skill(id build.SkillID) (skill.Contract, error) {
	i := slices.IndexFunc(k.Skills.Skills, func(c skill.Contract) bool { return c.SkillID == id })
	if i < 0 {
		return skill.Contract{}, fmt.Errorf("%w: unknown skill %s", ErrInvalid, id)
	}
	return k.Skills.Skills[i], nil
}

// Basic implements SourceKit.
func (k BKit) Basic(class build.ClassID) (skill.Contract, error) {
	id, ok := k.Basics[class]
	if !ok {
		return skill.Contract{}, fmt.Errorf("%w: no basic attack for class %s", ErrInvalid, class)
	}
	return k.Skill(id)
}

// Mechanics implements SourceKit.
func (k BKit) Mechanics(manual build.ManualID) (timeline.Mechanics, error) {
	m, ok := k.Manuals[manual]
	if !ok {
		return timeline.Mechanics{}, fmt.Errorf("%w: no mechanics for manual %s", ErrInvalid, manual)
	}
	return m, nil
}
