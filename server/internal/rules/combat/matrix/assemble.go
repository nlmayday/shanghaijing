package matrix

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// SourceKit supplies everything a loadout turns into (interface at the
// consumer, AGENTS.md §5). BKit implements it with the B-line formula
// packages; tests may use a fixture kit.
type SourceKit interface {
	Anchors(node build.Node) (attr.NodeAnchors, error)
	Naked(node build.Node, class build.ClassID) ([]attr.Source, error)
	Equipment(inst build.EquipmentInstance) ([]attr.Source, error)
	Sets(equipped []build.EquipmentInstance) ([]attr.Source, []combat.Trigger, error)
	Soul(inst build.SoulInstance, wearer attr.NodeAnchors) (SoulParts, error)
	Skill(id build.SkillID) (skill.Contract, error)
	Basic(class build.ClassID) (skill.Contract, error)
	// Mechanics returns the manual's sect mechanics (破绽, 剑气, 反击, 毒蚀,
	// 兽印, 协同, distance bands, …) as timeline data (P0-A14).
	Mechanics(manual build.ManualID) (timeline.Mechanics, error)
}

// SoulParts is what one equipped soul brings (rule I4): passive sources,
// the active ability (used only when the soul's active is enabled) and the
// mutation triggers.
type SoulParts struct {
	Sources  []attr.Source
	Ability  skill.Contract
	Triggers []combat.Trigger
}

// Assemble turns a loadout (B-line ruler builds, P0-B12, with bare body
// P0-B01 and soul passives P0-B10) into a timeline combatant: all sources
// aggregated into the combat-layer panel and snapshot, the skill bar, the
// active soul abilities (natal and second active), the basic attack and
// the set and unique triggers, and the manual's sect mechanics (P0-A14).
func Assemble(p Params, lo build.Loadout, kit SourceKit, id string, side int) (timeline.Combatant, error) {
	anchors, err := kit.Anchors(lo.Node)
	if err != nil {
		return timeline.Combatant{}, err
	}
	src, err := kit.Naked(lo.Node, lo.Class)
	if err != nil {
		return timeline.Combatant{}, fmt.Errorf("matrix: bare body: %w", err)
	}
	for _, e := range lo.Equipment {
		s, err := kit.Equipment(e)
		if err != nil {
			return timeline.Combatant{}, fmt.Errorf("matrix: equipment %s: %w", e.Slot, err)
		}
		src = append(src, s...)
	}
	setSrc, triggers, err := kit.Sets(lo.Equipment)
	if err != nil {
		return timeline.Combatant{}, fmt.Errorf("matrix: sets: %w", err)
	}
	src = append(src, setSrc...)
	var abilities []skill.Contract
	for _, s := range lo.Souls {
		parts, err := kit.Soul(s, anchors)
		if err != nil {
			return timeline.Combatant{}, fmt.Errorf("matrix: soul %s: %w", s.SpeciesID, err)
		}
		src = append(src, parts.Sources...)
		triggers = append(triggers, parts.Triggers...)
		if s.ActiveEnabled {
			abilities = append(abilities, parts.Ability)
		}
	}
	agg, err := attr.Aggregate(p.Attr, attr.LayerCombat, src, attr.Context{PanelVersion: 1, Anchors: anchors})
	if err != nil {
		return timeline.Combatant{}, fmt.Errorf("matrix: aggregate: %w", err)
	}
	basic, err := kit.Basic(lo.Class)
	if err != nil {
		return timeline.Combatant{}, err
	}
	var bar []skill.Contract
	for _, sid := range lo.SkillBar {
		c, err := kit.Skill(sid)
		if err != nil {
			return timeline.Combatant{}, fmt.Errorf("matrix: skill %s: %w", sid, err)
		}
		bar = append(bar, c)
	}
	mech, err := kit.Mechanics(lo.Manual)
	if err != nil {
		return timeline.Combatant{}, fmt.Errorf("matrix: mechanics %s: %w", lo.Manual, err)
	}
	snap := agg.Snapshot
	return timeline.Combatant{
		ID: id, Side: side, Loadout: lo, Panel: agg.Panel, Snapshot: &snap, Anchors: anchors,
		BasicAttack: basic, SkillBar: bar, SoulAbilities: abilities, Triggers: triggers, Mechanics: mech,
		Policy: timeline.Policy{Kind: timeline.PolicyFullRhythm},
	}, nil
}
