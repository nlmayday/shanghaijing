package loot

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// microPerBPS converts aptitude basis points to the stored parts per
// million (equipment_instances.aptitude_micro); a unit, not a game value.
const microPerBPS = 100

// equipmentDrop generates the next equipment request through rules/item
// and wraps it as the drop of draw seq, owned by own.
func (a *assembler) equipmentDrop(seq uint64, own lootplan.Owner) (lootplan.Drop, error) {
	req := a.res.Equipment[a.equip]
	req.AptitudeScheme = bind.SchemeNatural // natural drops (07 §5)
	gen, err := item.Generate(a.p.rules.Item, req, a.p.streams)
	if err != nil {
		return lootplan.Drop{}, fmt.Errorf("generate %s: %w", req.Template, err)
	}
	eq, err := equipmentOf(a.p.rules.Item, gen, req.GenEventID)
	if err != nil {
		return lootplan.Drop{}, err
	}
	liability, err := vendorLiability(a.p.rules, gen.Instance)
	if err != nil {
		return lootplan.Drop{}, err
	}
	d := a.drop(a.equip, lootplan.RollEquipment, seq, a.p.rules.GroundTTL.EquipmentMs, own)
	tmpl := gen.Instance.TemplateID
	if tmpl == "" {
		tmpl = req.Template
	}
	d.Item.Kind, d.Item.TemplateID, d.Item.Amount = instance.KindEquipment, string(tmpl), 1
	d.Equipment, d.VendorLiability = eq, liability
	d.HighValue = a.p.rules.HighValue(d)
	a.equip++
	return d, nil
}

// equipmentOf is the generation input stored for an instance (07 §15.1;
// combat-and-items.md rule I1): never computed attributes. The original
// owner is written by the first pickup (ISS-289).
func equipmentOf(p item.Params, res item.GenerateResult, gen uint64) (*instance.Equipment, error) {
	inst := res.Instance
	band, err := item.AptitudeBandOf(p, inst.Aptitude)
	if err != nil {
		return nil, fmt.Errorf("aptitude band: %w", err)
	}
	affixes := make([]instance.Affix, len(inst.Affixes))
	for i, x := range inst.Affixes {
		affixes[i] = instance.Affix{AffixID: string(x.AffixID), Tier: x.Tier, Value: x.Value}
	}
	return &instance.Equipment{ItemLevel: inst.ItemLevel, Node: int(inst.Node), SlotID: string(inst.Slot),
		QualityID: string(inst.Grade), AptitudeBandID: band, AptitudeMicro: int64(inst.Aptitude) * microPerBPS,
		Affixes: affixes, BaseShare: int64(inst.BaseShare), SetID: string(inst.SetID), UniqueID: string(inst.UniqueID),
		RuleVersion: res.FormulaVersion, SeedBranch: fmt.Sprintf("RNG_GEN/%d", gen)}, nil
}

// vendorLiability is the NPC sale price accrued when the piece is generated
// (econ.VendorPrice; 24 §7.1; ISS-292): slot weight, grade Q, template realm.
func vendorLiability(r Rules, inst build.EquipmentInstance) (int64, error) {
	var (
		weight   num.BPS
		q        num.RatioFP
		realm    build.RealmID
		okW, okQ bool
	)
	for _, s := range r.Item.Slots {
		if s.Slot == inst.Slot {
			weight, okW = s.Weight, true
		}
	}
	for _, g := range r.Item.Qualities {
		if g.Grade == inst.Grade {
			q, okQ = g.Multiplier, true
		}
	}
	for _, t := range r.Item.Templates {
		if t.Template == inst.TemplateID {
			realm = t.Realm
		}
	}
	if !okW || !okQ || realm == "" {
		return 0, fmt.Errorf("vendor liability of %s: slot %s grade %s unknown", inst.TemplateID, inst.Slot, inst.Grade)
	}
	v, err := econ.VendorPrice(r.Econ, weight, q, realm)
	if err != nil {
		return 0, fmt.Errorf("vendor liability of %s: %w", inst.TemplateID, err)
	}
	return v, nil
}
