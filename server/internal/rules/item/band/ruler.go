package band

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RulerLoadout returns the deterministic ruler build of a manual, band and
// node (02_requirements/23 §5, §6): the band's grade, key and other
// aptitude, enhancement and ruler affixes on eight same-realm base
// templates, the manual's sets and standard souls, and its skill bar.
func RulerLoadout(p Params, manual build.ManualID, b build.Band, node build.Node) (build.Loadout, error) {
	m, err := p.manual(manual)
	if err != nil {
		return build.Loadout{}, err
	}
	grade, ok := p.Ruler.Grade[b]
	if !ok {
		return build.Loadout{}, fmt.Errorf("%w: no ruler for band %s", ErrUnknown, b)
	}
	realm, err := p.nodeRealmID(node)
	if err != nil {
		return build.Loadout{}, err
	}
	lo := build.Loadout{Node: node, Class: m.Class, Manual: m.Manual, SkillBar: slices.Clone(m.Skills)}
	for _, s := range p.Item.Slots {
		e, err := p.rulerPiece(m, b, grade, realm, node, s.Slot)
		if err != nil {
			return build.Loadout{}, err
		}
		lo.Equipment = append(lo.Equipment, e)
	}
	if err := p.placeAffixes(lo.Equipment, p.Ruler.Affixes[m.Role][b], p.Ruler.Tier[b], node); err != nil {
		return build.Loadout{}, fmt.Errorf("band: ruler %s %s: %w", manual, b, err)
	}
	for _, s := range m.Souls[b] {
		lo.Souls = append(lo.Souls, build.SoulInstance{SpeciesID: s.Species, ActiveSkillID: s.Skill, Grade: s.Grade,
			Aptitude: num.BPSScale, SourceType: s.SourceType, SourceCategory: build.SoulCategory(p.SoulCategory[s.SourceType]),
			SoulRealm: realm, ActiveEnabled: true})
	}
	return lo, nil
}

func (p Params) nodeRealmID(node build.Node) (build.RealmID, error) {
	for _, a := range p.Item.Anchors {
		if a.Node == node {
			return a.Realm, nil
		}
	}
	return "", fmt.Errorf("%w: node %d", ErrUnknown, node)
}

func (p Params) rulerPiece(m ManualRuler, b build.Band, grade build.Grade, realm build.RealmID, node build.Node, slot build.SlotID) (build.EquipmentInstance, error) {
	tmpl, err := p.template(realm, slot, m.Class)
	if err != nil {
		return build.EquipmentInstance{}, err
	}
	nominal, err := item.NominalBaseShare(p.Item, slot)
	if err != nil {
		return build.EquipmentInstance{}, err
	}
	share, err := nominal.MulInt(num.BPSScale).Round(num.HalfUp)
	if err != nil {
		return build.EquipmentInstance{}, err
	}
	apt := p.Ruler.OtherApt[b]
	if slices.Contains(p.KeySlots, slot) {
		apt = p.Ruler.KeyApt[b]
	}
	e := build.EquipmentInstance{TemplateID: tmpl, ItemLevel: int(node) * p.Item.LevelsPerNode, Node: node, Slot: slot,
		Grade: grade, Aptitude: apt, BaseShare: num.BPS(share), EnhanceLevel: p.Ruler.Enhance[b], RuleVersion: p.Item.Roll.Version}
	for _, sp := range m.Sets[b] {
		if slices.Contains(sp.Slots, slot) {
			e.SetID = sp.Set
		}
	}
	return e, nil
}

func (p Params) template(realm build.RealmID, slot build.SlotID, class build.ClassID) (build.TemplateID, error) {
	for _, t := range p.Item.Templates {
		if t.Realm == realm && t.Slot == slot && (len(t.Classes) == 0 || slices.Contains(t.Classes, class)) {
			return t.Template, nil
		}
	}
	return "", fmt.Errorf("%w: template for %s %s %s", ErrUnknown, realm, slot, class)
}

// placeAffixes spreads the ruler affixes over the pieces: most constrained
// family first, each copy on the legal piece with the fewest affixes (ties
// in slot order), respecting the grade's affix count and the exclusions.
func (p Params) placeAffixes(eq []build.EquipmentInstance, list []AffixCount, tier int, node build.Node) error {
	order := slices.Clone(list)
	slices.SortStableFunc(order, func(a, b AffixCount) int { return p.eligible(eq, a.Affix) - p.eligible(eq, b.Affix) })
	for _, ac := range order {
		for n := 0; n < ac.Count; n++ {
			best := -1
			for i := range eq {
				if p.canTake(eq[i], ac.Affix) && (best < 0 || len(eq[i].Affixes) < len(eq[best].Affixes)) {
					best = i
				}
			}
			if best < 0 {
				return fmt.Errorf("%w: no piece can take %s", ErrInvalidParams, ac.Affix)
			}
			v, err := item.AffixValue(p.Item, ac.Affix, tier, node)
			if err != nil {
				return err
			}
			eq[best].Affixes = append(eq[best].Affixes, build.Affix{AffixID: ac.Affix, Tier: tier, Value: v})
		}
	}
	return nil
}

func (p Params) eligible(eq []build.EquipmentInstance, id build.AffixID) int {
	n := 0
	for _, e := range eq {
		if slices.Contains(p.Item.Roll.Pools[e.Slot], id) {
			n++
		}
	}
	return n
}

func (p Params) canTake(e build.EquipmentInstance, id build.AffixID) bool {
	if !slices.Contains(p.Item.Roll.Pools[e.Slot], id) || len(e.Affixes) >= p.maxAffixes(e.Grade) {
		return false
	}
	for _, a := range e.Affixes {
		if a.AffixID == id {
			return false
		}
	}
	for _, ex := range p.Item.Exclusions {
		if !slices.Contains(ex.Members, id) || slices.Contains(ex.CoexistOnly, e.Slot) {
			continue
		}
		n := 0
		for _, a := range e.Affixes {
			if slices.Contains(ex.Members, a.AffixID) {
				n++
			}
		}
		if n >= ex.Max {
			return false
		}
	}
	return true
}

// maxAffixes is the largest affix count the grade can roll.
func (p Params) maxAffixes(g build.Grade) int {
	w := p.Item.Roll.Count[g]
	for k := len(w) - 1; k >= 0; k-- {
		if w[k] > 0 {
			return k
		}
	}
	return 0
}

// Coefficients are equipment coefficients per axis: equipment stats over
// the standard (ling, aptitude 1.00, +0) set, 02_requirements/23 §6.
type Coefficients struct {
	Attack  item.EPU
	HP      item.EPU
	Defense item.EPU
}

// EquipmentCoefficients returns Σ slot base EPU × Q × aptitude × (1 + enhance
// bonus) over the axis total, i.e. grade × base-EPU-weighted aptitude × (1 +
// enhancement) per axis (02_requirements/23 §6).
func EquipmentCoefficients(p Params, lo build.Loadout) (Coefficients, error) {
	var atk, hp, def, ta, th, td item.EPU
	ta, th, td = item.NewEPU(0, 1), item.NewEPU(0, 1), item.NewEPU(0, 1)
	atk, hp, def = ta, th, td
	for _, s := range p.Item.Slots {
		ta, th, td = ta.Add(item.NewEPU(s.BaseEPU.Attack, 1)), th.Add(item.NewEPU(s.BaseEPU.HP, 1)), td.Add(item.NewEPU(s.BaseEPU.Defense, 1))
	}
	for _, e := range lo.Equipment {
		f, err := p.pieceFactor(e)
		if err != nil {
			return Coefficients{}, err
		}
		for _, s := range p.Item.Slots {
			if s.Slot == e.Slot {
				atk = atk.Add(f.MulInt(s.BaseEPU.Attack))
				hp = hp.Add(f.MulInt(s.BaseEPU.HP))
				def = def.Add(f.MulInt(s.BaseEPU.Defense))
			}
		}
	}
	if ta.Sign() == 0 || th.Sign() == 0 || td.Sign() == 0 {
		return Coefficients{}, invalid("zero axis total")
	}
	return Coefficients{Attack: atk.Div(ta), HP: hp.Div(th), Defense: def.Div(td)}, nil
}

func (p Params) pieceFactor(e build.EquipmentInstance) (item.EPU, error) {
	var q num.RatioFP
	for _, row := range p.Item.Qualities {
		if row.Grade == e.Grade {
			q = row.Multiplier
		}
	}
	if q == 0 || e.EnhanceLevel < 0 || e.EnhanceLevel >= len(p.EnhanceBonus) {
		return item.EPU{}, fmt.Errorf("%w: grade %q or enhance +%d", ErrUnknown, e.Grade, e.EnhanceLevel)
	}
	bonus := p.EnhanceBonus[e.EnhanceLevel]
	return item.NewEPU(int64(q), num.RatioScale).MulFrac(int64(e.Aptitude), num.BPSScale).
		MulFrac(num.BPSScale+int64(bonus), num.BPSScale), nil
}
