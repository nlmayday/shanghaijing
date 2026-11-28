package item

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Source groups of equipment stat sources.
const (
	SourceGroupBase    attr.Group = "equip.base"
	SourceGroupEnhance attr.Group = "equip.enhance"
	SourceGroupAffix   attr.Group = "equip.affix"
)

// UnitCosts are the EPU cost of one point of each base axis at a node.
type UnitCosts struct {
	Attack  EPU
	HP      EPU
	Defense EPU
}

// NodeOfLevel returns the growth node of an item level: ceil(level / levels
// per node) (02_requirements/21 §1).
func NodeOfLevel(p Params, itemLevel int) (build.Node, error) {
	if p.LevelsPerNode <= 0 || itemLevel < 1 || itemLevel > p.LevelsPerNode*len(p.Anchors) {
		return 0, fmt.Errorf("%w: item level %d", ErrBadInput, itemLevel)
	}
	return build.Node((itemLevel + p.LevelsPerNode - 1) / p.LevelsPerNode), nil
}

// axisTotals sums the slot base EPU per axis (1100/500/500 in the design).
func (p Params) axisTotals() AxisValues {
	var t AxisValues
	for _, s := range p.Slots {
		t = t.add(s.BaseEPU)
	}
	return t
}

// UnitCost returns the per-point EPU cost of attack, HP and defense at a
// node: axis EPU / (anchor × equipment share), inversely proportional to the
// node anchors (02_requirements/07 §6).
func UnitCost(p Params, node build.Node) (UnitCosts, error) {
	a, err := p.anchors(node)
	if err != nil {
		return UnitCosts{}, err
	}
	if a.Attack <= 0 || a.HP <= 0 || a.Defense <= 0 {
		return UnitCosts{}, fmt.Errorf("%w: node %d anchors not positive", ErrInvalidParams, node)
	}
	t := p.axisTotals()
	return UnitCosts{
		Attack:  NewEPU(t.Attack*num.BPSScale, a.Attack*int64(p.AxisShare.Attack)),
		HP:      NewEPU(t.HP*num.BPSScale, a.HP*int64(p.AxisShare.HP)),
		Defense: NewEPU(t.Defense*num.BPSScale, a.Defense*int64(p.AxisShare.Defense)),
	}, nil
}

// BaseEPU returns the actual base EPU of base stats at a node: each axis
// value × the node unit cost (02_requirements/07 §7 "实际基础EPU").
func BaseEPU(p Params, node build.Node, v AxisValues) (EPU, error) {
	u, err := UnitCost(p, node)
	if err != nil {
		return EPU{}, err
	}
	return u.Attack.MulInt(v.Attack).Add(u.HP.MulInt(v.HP)).Add(u.Defense.MulInt(v.Defense)), nil
}

// NaturalBudget returns a piece's natural total budget: natural total × slot
// weight × Q × R (02_requirements/07 §6).
func NaturalBudget(p Params, slot build.SlotID, grade build.Grade, aptitude num.BPS) (EPU, error) {
	s, err := p.slot(slot)
	if err != nil {
		return EPU{}, err
	}
	q, err := p.quality(grade)
	if err != nil {
		return EPU{}, err
	}
	if aptitude <= 0 {
		return EPU{}, fmt.Errorf("%w: aptitude %d", ErrBadInput, aptitude)
	}
	return NewEPU(p.NaturalTotal, 1).MulFrac(int64(s.Weight), num.BPSScale).
		MulFrac(int64(q.Multiplier), num.RatioScale).MulFrac(int64(aptitude), num.BPSScale), nil
}

// NominalBaseShare is a slot's base EPU over its natural standard budget
// (70% for every slot in the design, 02_requirements/07 §6.1).
func NominalBaseShare(p Params, slot build.SlotID) (EPU, error) {
	s, err := p.slot(slot)
	if err != nil {
		return EPU{}, err
	}
	return NewEPU(s.BaseEPU.sum()*num.BPSScale, p.NaturalTotal*int64(s.Weight)), nil
}

// BaseStats returns the base stats of a template at an item level, grade and
// aptitude with the nominal base share: the configured table value × Q × R,
// rounded once (02_requirements/21 §3; DEC-2026-045).
func BaseStats(p Params, template build.TemplateID, itemLevel int, grade build.Grade, aptitude num.BPS) (AxisValues, error) {
	t, node, err := p.templateAt(template, itemLevel)
	if err != nil {
		return AxisValues{}, err
	}
	return p.scaledBase(t.Slot, node, grade, aptitude, 0, 0)
}

func (p Params) templateAt(template build.TemplateID, itemLevel int) (TemplateRow, build.Node, error) {
	t, err := p.template(template)
	if err != nil {
		return TemplateRow{}, 0, err
	}
	node, err := NodeOfLevel(p, itemLevel)
	if err != nil {
		return TemplateRow{}, 0, err
	}
	a, err := p.anchors(node)
	if err != nil {
		return TemplateRow{}, 0, err
	}
	if t.Realm != "" && a.Realm != t.Realm {
		return TemplateRow{}, 0, fmt.Errorf("%w: template %s (%s) at item level %d (%s)", ErrBadInput, template, t.Realm, itemLevel, a.Realm)
	}
	return t, node, nil
}

// scaledBase returns round(table × Q × R × share/nominal × (1 + bonus)).
// share 0 means the nominal share.
func (p Params) scaledBase(slot build.SlotID, node build.Node, grade build.Grade, aptitude, share, bonus num.BPS) (AxisValues, error) {
	v, err := tableStats(p, node, slot)
	if err != nil {
		return AxisValues{}, err
	}
	q, err := p.quality(grade)
	if err != nil {
		return AxisValues{}, err
	}
	if aptitude <= 0 || share < 0 || bonus < 0 {
		return AxisValues{}, fmt.Errorf("%w: aptitude %d share %d bonus %d", ErrBadInput, aptitude, share, bonus)
	}
	f := NewEPU(int64(q.Multiplier), num.RatioScale).MulFrac(int64(aptitude), num.BPSScale).
		MulFrac(num.BPSScale+int64(bonus), num.BPSScale)
	if share != 0 {
		nominal, err := NominalBaseShare(p, slot)
		if err != nil {
			return AxisValues{}, err
		}
		f = f.MulFrac(int64(share), num.BPSScale).Div(nominal)
	}
	var out AxisValues
	for _, ax := range []struct {
		in  int64
		out *int64
	}{{v.Attack, &out.Attack}, {v.HP, &out.HP}, {v.Defense, &out.Defense}} {
		if *ax.out, err = f.MulInt(ax.in).Round(p.BaseRounding); err != nil {
			return AxisValues{}, err
		}
	}
	return out, nil
}

// InstanceSources returns an instance's stat sources: base stats (table ×
// Q × R × base share), an enhancement entry for the bonus passed in (from
// forge.EnhanceBonus), and affixes. Attack is emitted as equal ATK_MIN and
// ATK_MAX sources carrying the average attack (DEC-2026-056). Base share 0
// is read as the nominal share.
func InstanceSources(p Params, inst build.EquipmentInstance, enhanceBonus num.BPS) ([]attr.Source, error) {
	t, node, err := p.templateAt(inst.TemplateID, inst.ItemLevel)
	if err != nil {
		return nil, err
	}
	if inst.Node != 0 && inst.Node != node {
		return nil, fmt.Errorf("%w: instance node %d, item level %d gives %d", ErrBadInput, inst.Node, inst.ItemLevel, node)
	}
	base, err := p.scaledBase(t.Slot, node, inst.Grade, inst.Aptitude, inst.BaseShare, 0)
	if err != nil {
		return nil, err
	}
	enhanced, err := p.scaledBase(t.Slot, node, inst.Grade, inst.Aptitude, inst.BaseShare, enhanceBonus)
	if err != nil {
		return nil, err
	}
	srcs := axisSources(t.Slot, SourceGroupBase, base)
	srcs = append(srcs, axisSources(t.Slot, SourceGroupEnhance, AxisValues{
		Attack: enhanced.Attack - base.Attack, HP: enhanced.HP - base.HP, Defense: enhanced.Defense - base.Defense})...)
	affix, err := p.affixSources(t.Slot, node, inst.Affixes)
	if err != nil {
		return nil, err
	}
	return append(srcs, affix...), nil
}

func axisSources(slot build.SlotID, group attr.Group, v AxisValues) []attr.Source {
	var out []attr.Source
	add := func(stat attr.StatID, raw int64) {
		if raw == 0 {
			return
		}
		out = append(out, attr.Source{ID: attr.SourceID(fmt.Sprintf("%s.%s.%s", group, slot, stat)),
			Group: group, Stat: stat, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: raw})
	}
	add(attr.StatAtkMin, v.Attack)
	add(attr.StatAtkMax, v.Attack)
	add(attr.StatHPMax, v.HP)
	add(attr.StatDef, v.Defense)
	return out
}

// affixSources is filled in by P0-B04; until then instances with affixes are
// refused rather than silently dropping stats.
func (p Params) affixSources(slot build.SlotID, node build.Node, affixes []build.Affix) ([]attr.Source, error) {
	if len(affixes) > 0 {
		return nil, fmt.Errorf("%w: affix sources need the affix table (P0-B04)", ErrBadInput)
	}
	return nil, nil
}
