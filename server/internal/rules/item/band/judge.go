package band

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// Condition IDs reported by Judge.
const (
	CondSlotsFull   = "SLOTS_FULL"
	CondWeaponClass = "WEAPON_CLASS"
	CondNatal       = "NATAL_SOUL"
	CondMinRealm    = "MIN_REALM"
	CondEquipLayer  = "EQUIP_LAYER"
	CondGradeSlots  = "GRADE_SLOTS"
	CondEnhance     = "ENHANCE"
	CondQualified   = "QUALIFIED_AFFIXES"
	CondKeyApt      = "KEY_APTITUDE"
	CondOtherApt    = "OTHER_APTITUDE"
	CondSetCombo    = "SET_COMBO"
	CondSoulCount   = "SOUL_COUNT"
	CondSoulGrade   = "SOUL_GRADE"
	CondWildSoul    = "WILD_SOUL"
	CondDistinct    = "DISTINCT_ACTIVE"
)

// facts are the loadout properties every band rule reads.
type facts struct {
	charRealm  int
	slots      map[build.SlotID]build.EquipmentInstance
	realms     map[build.SlotID]int
	weaponOK   bool
	qualified  int
	thresholds []int // active set thresholds, highest first
}

func (p Params) gather(lo build.Loadout) (facts, error) {
	charRealm, err := p.nodeRealm(lo.Node)
	if err != nil {
		return facts{}, err
	}
	f := facts{charRealm: charRealm, slots: map[build.SlotID]build.EquipmentInstance{}, realms: map[build.SlotID]int{}, weaponOK: true}
	quals := p.Qualified[lo.Manual]
	for _, e := range lo.Equipment {
		f.slots[e.Slot] = e
		node, err := item.NodeOfLevel(p.Item, e.ItemLevel)
		if err != nil {
			return facts{}, err
		}
		if f.realms[e.Slot], err = p.nodeRealm(node); err != nil {
			return facts{}, err
		}
		if !p.weaponFits(e, lo.Class) {
			f.weaponOK = false
		}
		for _, a := range e.Affixes {
			if slices.Contains(quals, a.AffixID) {
				f.qualified++
			}
		}
	}
	sets, err := item.SetEffects(p.Item, lo.Equipment)
	if err != nil {
		return facts{}, err
	}
	for _, a := range sets.Active {
		f.thresholds = append(f.thresholds, a.Threshold)
	}
	slices.SortFunc(f.thresholds, func(a, b int) int { return b - a })
	return f, nil
}

func (p Params) nodeRealm(node build.Node) (int, error) {
	for _, a := range p.Item.Anchors {
		if a.Node == node {
			if o := p.realmOrder(a.Realm); o >= 0 {
				return o, nil
			}
		}
	}
	return 0, fmt.Errorf("%w: realm of node %d", ErrUnknown, node)
}

// weaponFits is false for a class-restricted template of another class.
func (p Params) weaponFits(e build.EquipmentInstance, class build.ClassID) bool {
	for _, t := range p.Item.Templates {
		if t.Template == e.TemplateID {
			return len(t.Classes) == 0 || slices.Contains(t.Classes, class)
		}
	}
	return false
}

// Judge returns the highest band whose hard conditions all hold and every
// condition's state (02_requirements/23 §3). A wrong-sect weapon makes the
// build illegal and caps it at G0. Judge reads only structure (slots,
// grades, aptitude, enhancement, qualified affixes, sets, souls), never a
// numeric ruler (CBT-B09).
func Judge(p Params, lo build.Loadout) (Result, error) {
	f, err := p.gather(lo)
	if err != nil {
		return Result{}, err
	}
	res := Result{FormulaVersion: p.FormulaVersion, Band: build.BandG0, Legal: f.weaponOK}
	for _, rule := range p.Bands {
		conds, err := p.evaluate(rule, lo, f)
		if err != nil {
			return Result{}, err
		}
		res.Conditions = append(res.Conditions, conds...)
		met := true
		for _, c := range conds {
			met = met && c.Met
		}
		if met && f.weaponOK {
			res.Band = rule.Band
		}
	}
	return res, nil
}

func cond(id string, b build.Band, met bool, format string, a ...any) Condition {
	return Condition{ID: id, Band: b, Met: met, Detail: fmt.Sprintf(format, a...)}
}

func (p Params) evaluate(r BandRule, lo build.Loadout, f facts) ([]Condition, error) {
	out := []Condition{
		cond(CondSlotsFull, r.Band, len(f.slots) == len(p.Item.Slots) && p.allSlots(f), "%d of %d slots", len(f.slots), len(p.Item.Slots)),
		cond(CondWeaponClass, r.Band, f.weaponOK, "class %s", lo.Class),
		p.layerCondition(r, f),
	}
	if r.MinRealm != "" {
		out = append(out, cond(CondMinRealm, r.Band, f.charRealm >= p.realmOrder(r.MinRealm), "needs %s", r.MinRealm))
	}
	if r.GradeSlots.Count > 0 {
		n := p.countGrade(f, r.GradeSlots.Grade)
		out = append(out, cond(CondGradeSlots, r.Band, n >= r.GradeSlots.Count, "%d slots %s+, need %d", n, r.GradeSlots.Grade, r.GradeSlots.Count))
	}
	if r.Enhance > 0 {
		low := minEnhance(f)
		out = append(out, cond(CondEnhance, r.Band, low >= r.Enhance, "lowest +%d, need +%d", low, r.Enhance))
	}
	if r.Qualified > 0 {
		out = append(out, cond(CondQualified, r.Band, f.qualified >= r.Qualified, "%d qualified, need %d", f.qualified, r.Qualified))
	}
	out = append(out, p.aptitudeConditions(r, f)...)
	if len(r.SetCombos) > 0 {
		met, err := p.combosMet(r.SetCombos, r.MinSetPieces, lo, f)
		if err != nil {
			return nil, err
		}
		out = append(out, cond(CondSetCombo, r.Band, met, "active thresholds %v, equivalent pieces counted, at least %d real", f.thresholds, r.MinSetPieces))
	}
	return append(out, p.soulConditions(r, lo.Souls)...), nil
}

func (p Params) allSlots(f facts) bool {
	for _, s := range p.Item.Slots {
		if _, ok := f.slots[s.Slot]; !ok {
			return false
		}
	}
	return true
}

func (p Params) layerCondition(r BandRule, f facts) Condition {
	ok := true
	want := p.realmOrder(r.Equip.Realm)
	for _, realm := range f.realms {
		switch r.Equip.Mode {
		case LayerSame:
			ok = ok && realm == f.charRealm
		case LayerFrom:
			ok = ok && realm >= want && realm <= f.charRealm
		case LayerAt:
			ok = ok && realm == want
		}
	}
	return cond(CondEquipLayer, r.Band, ok, "%s %s", r.Equip.Mode, r.Equip.Realm)
}

func (p Params) countGrade(f facts, g build.Grade) int {
	n := 0
	for _, e := range f.slots {
		if p.gradeOrder(e.Grade) >= p.gradeOrder(g) {
			n++
		}
	}
	return n
}

func minEnhance(f facts) int {
	low := -1
	for _, e := range f.slots {
		if low < 0 || e.EnhanceLevel < low {
			low = e.EnhanceLevel
		}
	}
	return max(low, 0)
}

// aptitudeConditions judges the aptitude floors on loose pieces only: set
// pieces are not held to them (DEC-2026-093, 23 §3).
func (p Params) aptitudeConditions(r BandRule, f facts) []Condition {
	var out []Condition
	if r.KeyApt > 0 {
		ok := true
		for _, s := range p.KeySlots {
			e := f.slots[s]
			ok = ok && (e.SetID != "" || e.Aptitude >= r.KeyApt)
		}
		out = append(out, cond(CondKeyApt, r.Band, ok, "loose key slots ≥ %d", r.KeyApt))
	}
	if r.OtherApt > 0 {
		ok := true
		for slot, e := range f.slots {
			if !slices.Contains(p.KeySlots, slot) && e.SetID == "" {
				ok = ok && e.Aptitude >= r.OtherApt
			}
		}
		out = append(out, cond(CondOtherApt, r.Band, ok, "other loose slots ≥ %d", r.OtherApt))
	}
	return out
}

func (p Params) soulConditions(r BandRule, souls []build.SoulInstance) []Condition {
	var out []Condition
	natal, grade, wild := 0, 0, 0
	actives := map[build.SkillID]bool{}
	for _, s := range souls {
		cat := p.soulCategory(s)
		if cat == CategoryNatal {
			natal++
		}
		if r.SoulGrade.Count > 0 && p.gradeOrder(s.Grade) >= p.gradeOrder(r.SoulGrade.Grade) {
			grade++
		}
		if r.WildGrade.Count > 0 && cat == CategoryWild && p.gradeOrder(s.Grade) >= p.gradeOrder(r.WildGrade.Grade) {
			wild++
		}
		actives[s.ActiveSkillID] = true
	}
	if r.Natal {
		out = append(out, cond(CondNatal, r.Band, natal > 0, "%d natal souls", natal))
	}
	if r.Souls > 0 {
		out = append(out, cond(CondSoulCount, r.Band, len(souls) >= r.Souls, "%d souls, need %d", len(souls), r.Souls))
	}
	if r.SoulGrade.Count > 0 {
		out = append(out, cond(CondSoulGrade, r.Band, grade >= r.SoulGrade.Count, "%d souls %s+", grade, r.SoulGrade.Grade))
	}
	if r.WildGrade.Count > 0 {
		out = append(out, cond(CondWildSoul, r.Band, wild >= r.WildGrade.Count, "%d wild souls %s+", wild, r.WildGrade.Grade))
	}
	if r.DistinctActive {
		out = append(out, cond(CondDistinct, r.Band, len(actives) == len(souls), "%d distinct actives", len(actives)))
	}
	return out
}

// QualifiedInSlot returns how many of a slot's legal families qualify for a
// manual, and the slot's legal family count (02_requirements/23 §3).
func QualifiedInSlot(p Params, manual build.ManualID, slot build.SlotID) (int, int) {
	pool := p.Item.Roll.Pools[slot]
	q := 0
	for _, id := range pool {
		if slices.Contains(p.Qualified[manual], id) {
			q++
		}
	}
	return q, len(pool)
}

// soulCategory reads the instance's source category, falling back to the
// source_type mapping only when the field is empty.
func (p Params) soulCategory(s build.SoulInstance) string {
	if s.SourceCategory != "" {
		return string(s.SourceCategory)
	}
	return p.SoulCategory[s.SourceType]
}
