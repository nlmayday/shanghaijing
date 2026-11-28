package item

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
)

// SourceGroupSet groups set and unique effect stat sources.
const SourceGroupSet attr.Group = "equip.set"

// setCount is the counting state of one set over a loadout.
type setCount struct {
	slots  map[build.SlotID]bool
	allTop bool
}

// countSets counts set pieces: instances of the same set from different
// realms merge, each slot counts once (02_requirements/21 §6).
func (p Params) countSets(equipped []build.EquipmentInstance) (map[build.SetID]*setCount, error) {
	out := map[build.SetID]*setCount{}
	for _, inst := range equipped {
		if inst.SetID == "" {
			continue
		}
		s, err := p.set(inst.SetID)
		if err != nil {
			return nil, err
		}
		c := out[s.Set]
		if c == nil {
			c = &setCount{slots: map[build.SlotID]bool{}, allTop: true}
			out[s.Set] = c
		}
		if c.slots[inst.Slot] || !slices.Contains(s.Slots, inst.Slot) {
			continue
		}
		c.slots[inst.Slot] = true
		if s.TopRealm != "" {
			node, err := NodeOfLevel(p, inst.ItemLevel)
			if err != nil {
				return nil, err
			}
			a, err := p.anchors(node)
			if err != nil {
				return nil, err
			}
			c.allTop = c.allTop && a.Realm == s.TopRealm
		}
	}
	return out, nil
}

// reached returns the index of the highest threshold the count reaches, or
// −1. The top threshold of a set with TopRealm needs every counted piece
// from that realm; otherwise the next lower threshold is the cap.
func (s SetRow) reached(c *setCount) int {
	idx := -1
	for i, th := range s.Thresholds {
		if len(c.slots) >= th.Pieces {
			idx = i
		}
	}
	if idx == len(s.Thresholds)-1 && s.TopRealm != "" && !c.allTop {
		idx--
	}
	return idx
}

// SetEffects counts set pieces over the equipped instances and returns the
// active set thresholds (cumulative) and unique effects with their stat
// sources and triggers. A unique never counts as a set piece; an instance
// carrying both a set and a unique is refused.
func SetEffects(p Params, equipped []build.EquipmentInstance) (SetEffectResult, error) {
	for _, inst := range equipped {
		if inst.SetID != "" && inst.UniqueID != "" {
			return SetEffectResult{}, fmt.Errorf("%w: %s is both set %s and unique %s", ErrBadInput, inst.TemplateID, inst.SetID, inst.UniqueID)
		}
	}
	counts, err := p.countSets(equipped)
	if err != nil {
		return SetEffectResult{}, err
	}
	var res SetEffectResult
	for _, s := range p.Sets { // configuration order keeps the output stable
		c, ok := counts[s.Set]
		if !ok {
			continue
		}
		idx := s.reached(c)
		if idx < 0 {
			continue
		}
		res.Active = append(res.Active, ActiveSet{SetID: s.Set, Pieces: len(c.slots), Threshold: s.Thresholds[idx].Pieces})
		for _, th := range s.Thresholds[:idx+1] {
			if err := p.addEffect(&res, string(s.Set), th.Effect); err != nil {
				return SetEffectResult{}, err
			}
		}
	}
	for _, inst := range equipped {
		if inst.UniqueID == "" {
			continue
		}
		u, err := p.unique(inst.UniqueID)
		if err != nil {
			return SetEffectResult{}, err
		}
		if u.Effect != "" {
			if err := p.addEffect(&res, string(u.Unique), u.Effect); err != nil {
				return SetEffectResult{}, err
			}
		}
	}
	return res, nil
}

func (p Params) addEffect(res *SetEffectResult, owner, effectID string) error {
	e, err := p.effect(effectID)
	if err != nil {
		return err
	}
	for _, st := range e.Stats {
		var conds []attr.ConditionTag
		if st.Condition != "" {
			conds = []attr.ConditionTag{st.Condition}
		}
		res.Sources = append(res.Sources, attr.Source{
			ID: attr.SourceID(fmt.Sprintf("%s.%s.%s.%s", SourceGroupSet, owner, e.Effect, st.Stat)), Group: SourceGroupSet,
			Stat: st.Stat, Kind: st.Kind, Layer: attr.LayerPermanent, Conditions: conds, Raw: st.Raw,
		})
	}
	if e.Trigger != nil {
		res.Triggers = append(res.Triggers, combat.Trigger{ID: owner + "." + e.Effect, Source: owner, On: e.Trigger.On,
			EffectID: e.Effect, MinInterval: e.Trigger.ICD, PVPSelfScale: e.Trigger.PVPSelfScale})
	}
	return nil
}

// CheckInstanceRules checks the per-piece rules of 02_requirements/07 §7.1,
// §8 and §10: not both set and unique, at most one special passive, and no
// affix whose exclusion group conflicts with the unique's cooldown group
// (low-HP reduction next to a life-saving unique).
func CheckInstanceRules(p Params, inst build.EquipmentInstance) error {
	if inst.SetID != "" && inst.UniqueID != "" {
		return fmt.Errorf("%w: both set and unique", ErrBadInput)
	}
	special := 0
	blocked, err := p.blockedFamilies(inst.UniqueID)
	if err != nil {
		return err
	}
	for _, af := range inst.Affixes {
		a, err := p.affix(af.AffixID)
		if err != nil {
			return err
		}
		if a.Special {
			special++
		}
		if slices.Contains(blocked, af.AffixID) {
			return fmt.Errorf("%w: affix %s conflicts with unique %s", ErrBadInput, af.AffixID, inst.UniqueID)
		}
	}
	if special > 1 {
		return fmt.Errorf("%w: %d special passives on one piece", ErrBadInput, special)
	}
	return nil
}

// blockedFamilies lists the affixes an exclusion group forbids next to the
// unique's effect cooldown group.
func (p Params) blockedFamilies(unique build.UniqueID) ([]build.AffixID, error) {
	if unique == "" {
		return nil, nil
	}
	u, err := p.unique(unique)
	if err != nil {
		return nil, err
	}
	if u.Effect == "" {
		return nil, nil
	}
	e, err := p.effect(u.Effect)
	if err != nil || e.CooldownGroup == "" {
		return nil, err
	}
	var out []build.AffixID
	for _, ex := range p.Exclusions {
		if slices.Contains(ex.ConflictGroups, e.CooldownGroup) {
			out = append(out, ex.Members...)
		}
	}
	return out, nil
}
