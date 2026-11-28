package item

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ErrInvalidParams marks a parameter set that fails Validate.
var ErrInvalidParams = errors.New("item: invalid params")

// ErrUnknown marks a template, slot, grade or node missing from Params.
var ErrUnknown = errors.New("item: unknown id")

// ErrBadInput marks an input a formula refuses.
var ErrBadInput = errors.New("item: bad input")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidParams, fmt.Sprintf(format, a...))
}

// AxisValues holds one value per base axis: attack, HP, defense.
type AxisValues struct {
	Attack  int64
	HP      int64
	Defense int64
}

func (a AxisValues) add(o AxisValues) AxisValues {
	return AxisValues{Attack: a.Attack + o.Attack, HP: a.HP + o.HP, Defense: a.Defense + o.Defense}
}

func (a AxisValues) sum() int64 { return a.Attack + a.HP + a.Defense }

// SlotRow is one slots row (06_data/04 §6.1).
type SlotRow struct {
	Slot        build.SlotID
	Weight      num.BPS
	ClassWeapon bool       // class_restriction = CLASS_WEAPON
	BaseEPU     AxisValues // base_epu{attack_epu, hp_epu, defense_epu}
}

// QualityRow is one qualities row (06_data/04 §6.2).
type QualityRow struct {
	Grade      build.Grade
	Order      int
	Multiplier num.RatioFP // base_multiplier_fp, quality coefficient Q
}

// TemplateRow is the part of equipment_templates the formulas need.
type TemplateRow struct {
	Template build.TemplateID
	Slot     build.SlotID
	Realm    build.RealmID   // realm_band
	Classes  []build.ClassID // allowed_classes; empty = any class
}

// BaseStatRow is one cell group of the standard ling, aptitude 1.00, +0
// base table (02_requirements/21 §3; DEC-2026-045).
type BaseStatRow struct {
	Node  build.Node
	Slot  build.SlotID
	Stats AxisValues
}

// Params are the item parameters. Anchors are bound from realm.Anchors.
type Params struct {
	FormulaVersion string
	Anchors        []attr.NodeAnchors // nodes in order from node 1
	LevelsPerNode  int                // item levels per growth node
	Slots          []SlotRow
	Qualities      []QualityRow
	Templates      []TemplateRow
	BaseStats      []BaseStatRow
	NaturalTotal   int64         // natural standard budget of a full set, EPU
	AxisShare      AxisValuesBPS // equipment share of the node anchors
	BaseRounding   num.Rounding  // base value after × Q × R (round half up)

	AptitudeBands   []AptitudeBand
	AptitudeSchemes map[AptitudeScheme][]uint64 // weight per band, same order as AptitudeBands
	Affixes         []AffixRow
	Roll            RollTable
	Exclusions      []ExclusionRow
	TierCost        []int64      // tier_cost_epu T1..Tn, nominal EPU of non-base affixes
	AffixRounding   num.Rounding // anchor-percentage affix value rounding (ISS-073)

	Shares  map[EquipType]ShareRange // budgets.share_by_type
	Uniques []UniqueRow
	Sets    []SetRow
	Effects []EffectRow
	Pricing PricingParams
}

// AxisValuesBPS is one basis-point share per base axis.
type AxisValuesBPS struct {
	Attack  num.BPS
	HP      num.BPS
	Defense num.BPS
}

func (p Params) anchors(node build.Node) (attr.NodeAnchors, error) {
	for _, a := range p.Anchors {
		if a.Node == node {
			return a, nil
		}
	}
	return attr.NodeAnchors{}, fmt.Errorf("%w: node %d", ErrUnknown, node)
}

func (p Params) slot(id build.SlotID) (SlotRow, error) {
	for _, s := range p.Slots {
		if s.Slot == id {
			return s, nil
		}
	}
	return SlotRow{}, fmt.Errorf("%w: slot %q", ErrUnknown, id)
}

func (p Params) quality(g build.Grade) (QualityRow, error) {
	for _, q := range p.Qualities {
		if q.Grade == g {
			return q, nil
		}
	}
	return QualityRow{}, fmt.Errorf("%w: grade %q", ErrUnknown, g)
}

func (p Params) template(id build.TemplateID) (TemplateRow, error) {
	for _, t := range p.Templates {
		if t.Template == id {
			return t, nil
		}
	}
	return TemplateRow{}, fmt.Errorf("%w: template %q", ErrUnknown, id)
}

func tableStats(p Params, node build.Node, slot build.SlotID) (AxisValues, error) {
	for _, b := range p.BaseStats {
		if b.Node == node && b.Slot == slot {
			return b.Stats, nil
		}
	}
	return AxisValues{}, fmt.Errorf("%w: base stats node %d slot %q", ErrUnknown, node, slot)
}

// Validate checks the parameters: slot weights add to 100%, the base table
// covers every node and slot and satisfies the set conservation identity
// (02_requirements/21 §3, §9 item 3).
func (p Params) Validate() error {
	if p.FormulaVersion == "" || p.LevelsPerNode <= 0 || p.NaturalTotal <= 0 || !p.BaseRounding.Valid() {
		return invalid("formula version, levels per node, natural total or rounding missing")
	}
	if len(p.Anchors) == 0 {
		return invalid("no node anchors")
	}
	if err := p.validateSlots(); err != nil {
		return err
	}
	if err := p.validateQualitiesAndTemplates(); err != nil {
		return err
	}
	if err := p.validateBaseTable(); err != nil {
		return err
	}
	if err := p.validateAffixes(); err != nil {
		return err
	}
	if err := p.validateBudget(); err != nil {
		return err
	}
	return p.validateSets()
}

func (p Params) validateBudget() error {
	for _, t := range []EquipType{EquipNormal, EquipSetMember, EquipUnique} {
		s, ok := p.Shares[t]
		if !ok || s.BaseMin <= 0 || s.BaseMax < s.BaseMin || s.ReserveMax < s.ReserveMin || s.BaseMin+s.ReserveMin > num.BPSScale {
			return invalid("share range for %s missing or inconsistent", t)
		}
	}
	u := p.Shares[EquipUnique]
	for _, row := range p.Uniques {
		if _, err := p.slot(row.Slot); err != nil || row.Reserve < u.ReserveMin || row.Reserve > u.ReserveMax {
			return invalid("unique %s slot %q reserve %d", row.Unique, row.Slot, row.Reserve)
		}
	}
	return nil
}

func (p Params) validateSlots() error {
	var w num.BPS
	seen := map[build.SlotID]bool{}
	for _, s := range p.Slots {
		if s.Slot == "" || seen[s.Slot] || s.Weight <= 0 {
			return invalid("slot %q empty, duplicated or weightless", s.Slot)
		}
		seen[s.Slot] = true
		w += s.Weight
	}
	if w != num.BPSScale {
		return invalid("slot weights add to %d", w)
	}
	for _, s := range []num.BPS{p.AxisShare.Attack, p.AxisShare.HP, p.AxisShare.Defense} {
		if s <= 0 || s > num.BPSScale {
			return invalid("axis share %d", s)
		}
	}
	return nil
}

func (p Params) validateQualitiesAndTemplates() error {
	for i, q := range p.Qualities {
		if q.Grade == "" || q.Order != i+1 || q.Multiplier <= 0 {
			return invalid("quality %q order %d multiplier %d", q.Grade, q.Order, q.Multiplier)
		}
	}
	seen := map[build.TemplateID]bool{}
	for _, t := range p.Templates {
		if t.Template == "" || seen[t.Template] {
			return invalid("template %q empty or duplicated", t.Template)
		}
		seen[t.Template] = true
		if _, err := p.slot(t.Slot); err != nil {
			return invalid("template %s: %v", t.Template, err)
		}
	}
	return nil
}

func (p Params) validateBaseTable() error {
	for _, a := range p.Anchors {
		var set AxisValues
		for _, s := range p.Slots {
			v, err := tableStats(p, a.Node, s.Slot)
			if err != nil {
				return invalid("%v", err)
			}
			set = set.add(v)
		}
		want, err := p.setTarget(a)
		if err != nil {
			return err
		}
		if set != want {
			return invalid("node %d set base %+v, conservation identity wants %+v", a.Node, set, want)
		}
	}
	return nil
}

// setTarget is round(anchor × equipment share) per axis.
func (p Params) setTarget(a attr.NodeAnchors) (AxisValues, error) {
	atk, err1 := p.AxisShare.Attack.Apply(a.Attack, num.HalfUp)
	hp, err2 := p.AxisShare.HP.Apply(a.HP, num.HalfUp)
	def, err3 := p.AxisShare.Defense.Apply(a.Defense, num.HalfUp)
	if err := errors.Join(err1, err2, err3); err != nil {
		return AxisValues{}, err
	}
	return AxisValues{Attack: atk, HP: hp, Defense: def}, nil
}
