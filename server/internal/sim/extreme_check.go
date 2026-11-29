package sim

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// checkPiece is the legality check of one equipment instance against the
// item configuration and rules/item (07 §4, §5, §7, §7.1, §9, §10, §11,
// §16.1): template, slot, realm and class; grade; aptitude band; affix
// count and tiers the grade can roll; families from the slot pool, no
// duplicate, exclusion groups, unique conflicts; values from the tier
// tables; set and unique slots, classes and grade floors; enhance level;
// item.CheckInstanceRules and the budget recheck (item.Recheck).
func (e *CombatEnv) checkPiece(class build.ClassID, p build.EquipmentInstance) error {
	ip := e.Bundle.Item.Params
	if err := e.checkTemplate(class, p); err != nil {
		return err
	}
	if _, err := item.AptitudeBandOf(ip, p.Aptitude); err != nil {
		return err
	}
	if err := e.checkAffixes(p); err != nil {
		return err
	}
	if err := e.checkSetUnique(class, p); err != nil {
		return err
	}
	if p.EnhanceLevel < 0 || p.EnhanceLevel > len(e.Bundle.Forge.Params.Levels) {
		return fmt.Errorf("enhance +%d outside 0..+%d", p.EnhanceLevel, len(e.Bundle.Forge.Params.Levels))
	}
	if err := item.CheckInstanceRules(ip, p); err != nil {
		return err
	}
	rc, err := item.Recheck(ip, p)
	if err != nil {
		return err
	}
	if !rc.Fits {
		return fmt.Errorf("over budget: base %d + affix %d + reserved %d > natural %d", rc.Base, rc.Affix, rc.Reserved, rc.Natural)
	}
	return nil
}

func (e *CombatEnv) checkTemplate(class build.ClassID, p build.EquipmentInstance) error {
	ip := e.Bundle.Item.Params
	i := slices.IndexFunc(ip.Templates, func(t item.TemplateRow) bool { return t.Template == p.TemplateID })
	if i < 0 {
		return fmt.Errorf("unknown template %s", p.TemplateID)
	}
	t := ip.Templates[i]
	node, err := item.NodeOfLevel(ip, p.ItemLevel)
	if err != nil || node != p.Node {
		return fmt.Errorf("item level %d is not node %d (%v)", p.ItemLevel, p.Node, err)
	}
	realm, err := e.realmOf(node)
	if err != nil {
		return err
	}
	if t.Slot != p.Slot || (t.Realm != "" && t.Realm != realm) || (len(t.Classes) > 0 && !slices.Contains(t.Classes, class)) {
		return fmt.Errorf("template %s (%s, %s, %v) does not fit slot %s, %s, class %s", t.Template, t.Slot, t.Realm, t.Classes, p.Slot, realm, class)
	}
	if e.itemGradeOrder(p.Grade) < 0 {
		return fmt.Errorf("unknown grade %q", p.Grade)
	}
	return nil
}

func (e *CombatEnv) checkAffixes(p build.EquipmentInstance) error {
	ip := e.Bundle.Item.Params
	_, maxCount := weightRange(ip.Roll.Count[p.Grade])
	tLo, tHi := weightRange(ip.Roll.Tier[p.Grade])
	if len(p.Affixes) > maxCount {
		return fmt.Errorf("%d affixes, grade %s rolls at most %d", len(p.Affixes), p.Grade, maxCount)
	}
	blocked := e.blockedBy(p.UniqueID)
	var seen []build.AffixID
	for _, a := range p.Affixes {
		switch {
		case !slices.Contains(ip.Roll.Pools[p.Slot], a.AffixID):
			return fmt.Errorf("affix %s not in the %s pool", a.AffixID, p.Slot)
		case slices.Contains(seen, a.AffixID):
			return fmt.Errorf("affix %s twice", a.AffixID)
		case slices.Contains(blocked, a.AffixID) || excluded(ip, p.Slot, seen, a.AffixID):
			return fmt.Errorf("affix %s excluded next to %v", a.AffixID, seen)
		case a.Tier < tLo+1 || a.Tier > tHi+1:
			return fmt.Errorf("affix %s T%d outside T%d–T%d of %s", a.AffixID, a.Tier, tLo+1, tHi+1, p.Grade)
		}
		v, err := item.AffixValue(ip, a.AffixID, a.Tier, p.Node)
		if err != nil {
			return err
		}
		if v != a.Value {
			return fmt.Errorf("affix %s T%d value %d, tier table gives %d", a.AffixID, a.Tier, a.Value, v)
		}
		seen = append(seen, a.AffixID)
	}
	return nil
}

func (e *CombatEnv) checkSetUnique(class build.ClassID, p build.EquipmentInstance) error {
	ip := e.Bundle.Item.Params
	if p.SetID != "" {
		i := slices.IndexFunc(ip.Sets, func(s item.SetRow) bool { return s.Set == p.SetID })
		if i < 0 {
			return fmt.Errorf("unknown set %s", p.SetID)
		}
		s := ip.Sets[i]
		if !slices.Contains(s.Slots, p.Slot) || (s.Class != "" && s.Class != class) || e.itemGradeOrder(p.Grade) < e.itemGradeOrder(s.MinGrade) {
			return fmt.Errorf("set %s cannot be a %s %s piece for %s", s.Set, p.Grade, p.Slot, class)
		}
	}
	if p.UniqueID != "" {
		i := slices.IndexFunc(ip.Uniques, func(u item.UniqueRow) bool { return u.Unique == p.UniqueID })
		if i < 0 {
			return fmt.Errorf("unknown unique %s", p.UniqueID)
		}
		u := ip.Uniques[i]
		if u.Slot != p.Slot || (u.Class != "" && u.Class != class) || e.itemGradeOrder(p.Grade) < e.itemGradeOrder(u.MinGrade) {
			return fmt.Errorf("unique %s cannot be a %s %s piece for %s", u.Unique, p.Grade, p.Slot, class)
		}
	}
	return nil
}

// itemGradeOrder is a grade's order (-1 unknown; an empty floor is 0).
func (e *CombatEnv) itemGradeOrder(g build.Grade) int {
	if g == "" {
		return 0
	}
	for _, q := range e.Bundle.Item.Params.Qualities {
		if q.Grade == g {
			return q.Order
		}
	}
	return -1
}

func (e *CombatEnv) soulGradeOrder(g build.Grade) int {
	for _, q := range e.Bundle.Soul.Params.Grades {
		if q.Grade == g {
			return q.Order
		}
	}
	return -1
}

// checkSoul is the legality check of one soul against rules/soul (08 §2,
// §6, §8, §10): species, grade, aptitude band, the source category's grade
// cap, one passive from the species pool (soul.PassiveSources) and the
// ability contract.
func (e *CombatEnv) checkSoul(s build.SoulInstance) error {
	sp := e.Bundle.Soul.Params
	if _, err := e.soulSpecies(s.SpeciesID); err != nil {
		return err
	}
	if e.soulGradeOrder(s.Grade) < 0 {
		return fmt.Errorf("unknown soul grade %q", s.Grade)
	}
	if _, err := soul.AptitudeBandOf(sp, s.Aptitude); err != nil {
		return err
	}
	i := slices.IndexFunc(sp.Categories, func(c soul.CategoryRule) bool { return c.Category == soul.SourceCategory(s.SourceCategory) })
	if i < 0 {
		return fmt.Errorf("unknown source category %q", s.SourceCategory)
	}
	if max := sp.Categories[i].MaxGrade; e.soulGradeOrder(s.Grade) > e.soulGradeOrder(max) {
		return fmt.Errorf("%s soul cannot be %s (max %s)", s.SourceCategory, s.Grade, max)
	}
	if s.PassiveAffix == "" {
		return fmt.Errorf("soul has no passive")
	}
	a, err := e.anchors()
	if err != nil {
		return err
	}
	if _, err := soul.PassiveSources(sp, s, a); err != nil {
		return err
	}
	_, err = soul.AbilityContract(sp, s)
	return err
}

// checkG3 checks the G3 structure of build_band on a loadout (23 §3):
// eight distinct slots at the judge realm, enhance floor, the class set
// with at least min_true_set_pieces real pieces and either six of them or
// a generic set of two or more, the qualified-affix count, the loose
// key-slot aptitude floor, and the soul requirement.
func (e *CombatEnv) checkG3(lo build.Loadout) error {
	x := e.Extreme
	if err := e.checkSlots(lo); err != nil {
		return err
	}
	if err := e.checkSets(lo); err != nil {
		return err
	}
	q := 0
	for _, p := range lo.Equipment {
		for _, a := range p.Affixes {
			if slices.Contains(x.Qualified[lo.Manual][p.Slot], a.AffixID) {
				q++
			}
		}
		if p.SetID == "" && slices.Contains(x.KeySlots, p.Slot) && p.Aptitude < x.KeyApt {
			return fmt.Errorf("loose key slot %s aptitude %d < %d", p.Slot, p.Aptitude, x.KeyApt)
		}
	}
	if q < x.MinQualified {
		return fmt.Errorf("%d qualified affixes, need %d", q, x.MinQualified)
	}
	return e.checkG3Souls(lo.Souls)
}

func (e *CombatEnv) checkSlots(lo build.Loadout) error {
	seen := map[build.SlotID]bool{}
	for _, p := range lo.Equipment {
		i := slices.IndexFunc(e.Bundle.Item.Params.Templates, func(t item.TemplateRow) bool { return t.Template == p.TemplateID })
		if i < 0 || e.Bundle.Item.Params.Templates[i].Realm != e.Extreme.JudgeRealm {
			return fmt.Errorf("%s is not a %s piece", p.TemplateID, e.Extreme.JudgeRealm)
		}
		if p.EnhanceLevel < e.Extreme.Enhance {
			return fmt.Errorf("%s +%d below +%d", p.Slot, p.EnhanceLevel, e.Extreme.Enhance)
		}
		seen[p.Slot] = true
	}
	if len(seen) != e.Extreme.Slots || len(lo.Equipment) != e.Extreme.Slots {
		return fmt.Errorf("%d pieces on %d slots, need %d", len(lo.Equipment), len(seen), e.Extreme.Slots)
	}
	return nil
}

func (e *CombatEnv) checkSets(lo build.Loadout) error {
	count := map[build.SetID]int{}
	for _, p := range lo.Equipment {
		if p.SetID != "" {
			count[p.SetID]++
		}
	}
	class, generic := 0, 0
	for _, s := range e.Bundle.Item.Params.Sets {
		switch {
		case s.Class == lo.Class:
			class = max(class, count[s.Set])
		case s.Class == "":
			generic = max(generic, count[s.Set])
		}
	}
	if class < e.Extreme.MinTrue || (class < 6 && generic < 2) {
		return fmt.Errorf("class set %d pieces, generic %d: not a 6-set or 4+3/4+2", class, generic)
	}
	return nil
}

func (e *CombatEnv) checkG3Souls(souls []build.SoulInstance) error {
	x := e.Extreme
	natal, wild := 0, 0
	actives := map[build.SkillID]bool{}
	for _, s := range souls {
		if s.SourceCategory == build.SoulCategory(soul.CategoryNatal) {
			natal++
		}
		if s.SourceCategory == build.SoulCategory(soul.CategoryWild) && e.soulGradeOrder(s.Grade) >= e.soulGradeOrder(x.WildGrade.Grade) {
			wild++
		}
		actives[s.ActiveSkillID] = true
	}
	switch {
	case x.Natal && natal == 0:
		return fmt.Errorf("no natal soul")
	case len(souls) < x.SoulCount:
		return fmt.Errorf("%d souls, need %d", len(souls), x.SoulCount)
	case wild < x.WildGrade.Count:
		return fmt.Errorf("%d wild souls %s+, need %d", wild, x.WildGrade.Grade, x.WildGrade.Count)
	case x.Distinct && len(actives) != len(souls):
		return fmt.Errorf("duplicate soul actives")
	}
	for _, gc := range x.SoulGrades {
		n := 0
		for _, s := range souls {
			if e.soulGradeOrder(s.Grade) >= e.soulGradeOrder(gc.Grade) {
				n++
			}
		}
		if n < gc.Count {
			return fmt.Errorf("%d souls %s+, need %d", n, gc.Grade, gc.Count)
		}
	}
	return nil
}
