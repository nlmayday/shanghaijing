package sim

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// rulerSlot is the pseudo piece that carries the 23 §6 natural equipment
// stats (bare + share × coefficient) of a ruler body; the eight real slot
// pieces carry the ruler affixes and set membership (DEC-2026-092).
const rulerSlot build.SlotID = "ruler"

// rulerEquipment returns the ruler body's pieces: the natural pseudo piece,
// and for a band with a ruler (G1–G3) one piece per item slot with the
// band's set membership and ruler affixes. An AFFIX row without a tier
// leaves its affixes off (a configuration gap, see the report notes).
func (e *CombatEnv) rulerEquipment(m build.ManualID, band build.Band) ([]build.EquipmentInstance, error) {
	out := []build.EquipmentInstance{{Slot: rulerSlot}}
	if _, ok := e.Ruler.Equip[band]; !ok {
		return out, nil // G0 has no ruler (23 §6)
	}
	ip := e.Bundle.Item.Params
	node := e.Ruler.Node
	level := int(node) * ip.LevelsPerNode
	if n, err := item.NodeOfLevel(ip, level); err != nil || n != node {
		return nil, fmt.Errorf("sim: item level %d is not node %d (%v)", level, node, err)
	}
	aff := e.Loadout.Affixes[band][e.Loadout.Groups[m]]
	for _, s := range ip.Slots {
		p := build.EquipmentInstance{Slot: s.Slot, Node: node, ItemLevel: level}
		for _, sp := range e.Loadout.Sets[m][band] {
			if slices.Contains(sp.Slots, s.Slot) {
				p.SetID = sp.Set
			}
		}
		if aff.Tier > 0 {
			for _, u := range aff.Units {
				if !slices.Contains(u.Slots, s.Slot) {
					continue
				}
				v, err := item.AffixValue(ip, u.Affix, aff.Tier, node)
				if err != nil {
					return nil, fmt.Errorf("sim: ruler affix %s: %w", u.Affix, err)
				}
				p.Affixes = append(p.Affixes, build.Affix{AffixID: u.Affix, Tier: aff.Tier, Value: v})
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// rulerSouls returns the band's standard souls in slot order (23 §3, §5;
// DEC-2026-092): the natal soul and the second active with their actives
// enabled, the passive-slot soul without. The natal soul is natal-sourced,
// the build-slot souls are wild drops. A band without a SOUL row has none.
func (e *CombatEnv) rulerSouls(m build.ManualID, band build.Band) ([]build.SoulInstance, error) {
	row, ok := e.Loadout.Souls[band]
	if !ok {
		return nil, nil
	}
	plan, ok := e.Loadout.Plans[m]
	if !ok {
		return nil, fmt.Errorf("sim: manual %s has no soul plan", m)
	}
	realm, err := e.realmOf(e.Ruler.Node)
	if err != nil {
		return nil, err
	}
	species := []build.SpeciesID{plan.Natal, plan.Second, plan.Third}
	grades := append([]build.Grade{row.Natal}, row.Slots...)
	if len(grades) > len(species) {
		return nil, fmt.Errorf("sim: band %s has %d souls, the plan of %s %d", band, len(grades), m, len(species))
	}
	passives := row.Passives[m]
	var out []build.SoulInstance
	for i, g := range grades {
		sp, err := e.soulSpecies(species[i])
		if err != nil {
			return nil, err
		}
		inst := build.SoulInstance{SpeciesID: species[i], ActiveSkillID: sp.Skill.SkillID, Grade: g, Aptitude: row.Aptitude,
			SoulRealm: realm, SourceType: build.SourceDrop, SourceCategory: build.SoulCategory(soul.CategoryWild),
			EquippedSlot: string(build.SoulSlotBuild), ActiveEnabled: i < activeSouls}
		if i < len(passives) {
			inst.PassiveAffix = passives[i] // DEC-2026-096
		}
		if i == 0 {
			inst.SourceType, inst.SourceCategory, inst.EquippedSlot = "", build.SoulCategory(soul.CategoryNatal), string(build.SoulSlotNatal)
		}
		out = append(out, inst)
	}
	return out, nil
}

// loadoutNote says what the ruler bodies wear (DEC-2026-092).
func (e *CombatEnv) loadoutNote() string {
	sets := 0
	for _, byBand := range e.Loadout.Sets {
		sets += len(byBand)
	}
	affixes := "标尺词条未计入（没有档位）"
	for _, byGroup := range e.Loadout.Affixes {
		for _, a := range byGroup {
			if a.Tier > 0 {
				affixes = "标尺词条按部位装配"
			}
		}
	}
	var souls []string
	for _, b := range e.Matrix.Cells.Bands {
		if s, ok := e.Loadout.Souls[b]; ok {
			souls = append(souls, fmt.Sprintf("%s %d 颗", b, 1+len(s.Slots)))
		}
	}
	return fmt.Sprintf("标尺装配（ruler_loadout）：套装件位 %d 行（功法×档位，计入常驻属性与触发）；标准魂 %s（本命与第二主动启用神通，每颗一条被动）；%s",
		sets, strings.Join(souls, "、"), affixes)
}

// activeSouls is how many souls (natal first) have their active enabled:
// at most two at once, the natal included (02_requirements/08 §4).
const activeSouls = 2

func (e *CombatEnv) soulSpecies(id build.SpeciesID) (soul.SpeciesRow, error) {
	for _, s := range e.Bundle.Soul.Params.Species {
		if s.Species == id {
			return s, nil
		}
	}
	return soul.SpeciesRow{}, fmt.Errorf("sim: unknown soul species %s", id)
}
