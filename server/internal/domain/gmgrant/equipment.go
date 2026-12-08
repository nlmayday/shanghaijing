package gmgrant

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// aptitudeScheme is the natural aptitude weighting (bind.SchemeNatural):
// a GM grant rolls like a natural drop when no aptitude is given.
const aptitudeScheme item.AptitudeScheme = "natural"

// microPerBPS converts aptitude basis points to the stored parts per
// million (equipment_instances.aptitude_micro).
const microPerBPS = 100

// attrAnchor is one growth node of the realm table (item.Params.Anchors).
type attrAnchor = attr.NodeAnchors

// refusal is a business refusal with its code and a developer detail.
type refusal struct {
	code   pb.ErrorCode
	detail string
}

func (r *refusal) Error() string { return r.code.String() + ": " + r.detail }

func unknownID(format string, args ...any) *refusal {
	return &refusal{code: pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, detail: fmt.Sprintf(format, args...)}
}

func outOfRange(format string, args ...any) *refusal {
	return &refusal{code: pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, detail: fmt.Sprintf(format, args...)}
}

// generateEquipment builds the generation input of one granted equipment
// instance (07 §15.1; combat-and-items.md rule I1): template, item level,
// quality and the RNG_GEN draws of genEvent, or the given aptitude and
// affixes, then the budget recheck. Only generation input is returned,
// never computed attributes. A spec the configuration does not allow is a
// refusal; err is an internal failure.
func generateEquipment(p item.Params, spec *pb.GrantEquipmentSpec, genEvent uint64, owner int64) (*instance.Equipment, *refusal, error) {
	tpl, level, ref := resolveTemplate(p, spec)
	if ref != nil {
		return nil, ref, nil
	}
	grade := build.Grade(spec.GetQualityId())
	if !slices.ContainsFunc(p.Qualities, func(q item.QualityRow) bool { return q.Grade == grade }) {
		return nil, unknownID("quality %q", spec.GetQualityId()), nil
	}
	res, err := item.Generate(p, item.GenerateRequest{GenEventID: genEvent, Template: tpl.Template, Slot: tpl.Slot,
		ItemLevel: level, Grade: grade, AptitudeScheme: aptitudeScheme}, contract.PlatformStreams{})
	if err != nil {
		return nil, nil, fmt.Errorf("gmgrant: generate %s: %w", tpl.Template, err)
	}
	if spec.AptitudeMicro != nil || len(spec.GetAffixes()) > 0 {
		var ref *refusal
		if res, ref, err = construct(p, spec, res, genEvent); ref != nil || err != nil {
			return nil, ref, err
		}
	}
	eq, err := toEquipment(p, res, genEvent, owner)
	return eq, nil, err
}

// resolveTemplate finds the template and the item level: the given one, or
// the first level of the template's realm. A level outside the realm is
// refused.
func resolveTemplate(p item.Params, spec *pb.GrantEquipmentSpec) (item.TemplateRow, int, *refusal) {
	i := slices.IndexFunc(p.Templates, func(t item.TemplateRow) bool { return string(t.Template) == spec.GetTemplateId() })
	if i < 0 {
		return item.TemplateRow{}, 0, unknownID("equipment template %q", spec.GetTemplateId())
	}
	tpl := p.Templates[i]
	first := slices.IndexFunc(p.Anchors, func(a attrAnchor) bool { return a.Realm == tpl.Realm })
	if first < 0 {
		return tpl, 0, unknownID("realm %s of template %s has no node", tpl.Realm, tpl.Template)
	}
	level := int(p.Anchors[first].Node-1)*p.LevelsPerNode + 1
	if spec.ItemLevel != nil {
		level = int(spec.GetItemLevel())
	}
	node, err := item.NodeOfLevel(p, level)
	if err != nil || !slices.ContainsFunc(p.Anchors, func(a attrAnchor) bool { return a.Node == node && a.Realm == tpl.Realm }) {
		return tpl, 0, outOfRange("item_level %d is not a level of realm %s", level, tpl.Realm)
	}
	return tpl, level, nil
}

// construct rebuilds a generated instance with the given aptitude and
// affixes, resets the base share to the generation's initial share and
// reruns the over-budget handling (item.FitBudget, 07 §7.2), as the
// workbench does (gmapi/calc).
func construct(p item.Params, spec *pb.GrantEquipmentSpec, res item.GenerateResult, genEvent uint64) (item.GenerateResult, *refusal, error) {
	inst := res.Instance
	if spec.AptitudeMicro != nil {
		a := spec.GetAptitudeMicro()
		if a <= 0 || a%microPerBPS != 0 {
			return res, outOfRange("aptitude_micro %d is not a positive multiple of %d", a, microPerBPS), nil
		}
		inst.Aptitude = num.BPS(a / microPerBPS)
		if _, err := item.AptitudeBandOf(p, inst.Aptitude); err != nil {
			return res, outOfRange("aptitude_micro %d: %v", a, err), nil
		}
	}
	if len(spec.GetAffixes()) > 0 {
		affixes, ref := givenAffixes(p, spec.GetAffixes(), inst)
		if ref != nil {
			return res, ref, nil
		}
		inst.Affixes = affixes
	}
	share, err := initialShare(p, inst)
	if err != nil {
		return res, nil, err
	}
	inst.BaseShare = share
	fit, err := item.FitBudget(p, inst, contract.PlatformStreams{}, genEvent)
	if errors.Is(err, item.ErrBadInput) {
		return res, outOfRange("budget: %v", err), nil
	}
	if err != nil {
		return res, nil, fmt.Errorf("gmgrant: fit budget: %w", err)
	}
	return item.GenerateResult{FormulaVersion: res.FormulaVersion, Instance: fit.Instance, Budget: fit.Budget,
		Steps: append(slices.Clone(res.Steps), fit.Steps...)}, nil, nil
}

// givenAffixes checks the given affixes against the slot's pool, the
// quality's affix count and tiers and the exclusion groups, and takes their
// values from the formula library at the instance's node.
func givenAffixes(p item.Params, picks []*pb.GrantAffixSpec, inst build.EquipmentInstance) ([]build.Affix, *refusal) {
	if most := len(p.Roll.Count[inst.Grade]) - 1; len(picks) > most {
		return nil, outOfRange("%d affixes, quality %s allows %d", len(picks), inst.Grade, most)
	}
	pool, tiers := p.Roll.Pools[inst.Slot], len(p.Roll.Tier[inst.Grade])
	out := make([]build.Affix, 0, len(picks))
	chosen := make([]build.AffixID, 0, len(picks))
	for _, f := range picks {
		id, tier := build.AffixID(f.GetAffixId()), int(f.GetTier())
		switch {
		case !slices.Contains(pool, id):
			return nil, outOfRange("affix %q is not in the %s pool", id, inst.Slot)
		case slices.Contains(chosen, id) || item.AffixExcluded(p, inst.Slot, chosen, id):
			return nil, outOfRange("affix %q is excluded next to %v", id, chosen)
		case tier < 1 || tier > tiers:
			return nil, outOfRange("affix %q tier %d outside 1..%d for quality %s", id, tier, tiers, inst.Grade)
		}
		v, err := item.AffixValue(p, id, tier, inst.Node)
		if err != nil {
			return nil, outOfRange("affix %q tier %d: %v", id, tier, err)
		}
		out = append(out, build.Affix{AffixID: id, Tier: tier, Value: v})
		chosen = append(chosen, id)
	}
	inst.Affixes = out
	if err := item.CheckInstanceRules(p, inst); err != nil {
		return nil, outOfRange("affixes: %v", err)
	}
	return out, nil
}

// initialShare is the generation's starting base share: the slot's nominal
// share capped by the equipment type's maximum (as item.Generate starts).
func initialShare(p item.Params, inst build.EquipmentInstance) (num.BPS, error) {
	n, err := item.NominalBaseShare(p, inst.Slot)
	if err != nil {
		return 0, fmt.Errorf("gmgrant: nominal share: %w", err)
	}
	v, err := n.MulInt(num.BPSScale).Round(num.HalfUp)
	if err != nil {
		return 0, fmt.Errorf("gmgrant: nominal share: %w", err)
	}
	t := item.EquipNormal
	switch {
	case inst.UniqueID != "":
		t = item.EquipUnique
	case inst.SetID != "":
		t = item.EquipSetMember
	}
	sr, ok := p.Shares[t]
	if !ok {
		return 0, fmt.Errorf("gmgrant: no share range for %s", t)
	}
	return min(num.BPS(v), sr.BaseMax), nil
}

// toEquipment keeps the generation input only (rule I1).
func toEquipment(p item.Params, res item.GenerateResult, genEvent uint64, owner int64) (*instance.Equipment, error) {
	inst := res.Instance
	band, err := item.AptitudeBandOf(p, inst.Aptitude)
	if err != nil {
		return nil, fmt.Errorf("gmgrant: aptitude band: %w", err)
	}
	affixes := make([]instance.Affix, len(inst.Affixes))
	for i, a := range inst.Affixes {
		affixes[i] = instance.Affix{AffixID: string(a.AffixID), Tier: a.Tier, Value: a.Value}
	}
	return &instance.Equipment{ItemLevel: inst.ItemLevel, Node: int(inst.Node), SlotID: string(inst.Slot),
		QualityID: string(inst.Grade), AptitudeBandID: band, AptitudeMicro: int64(inst.Aptitude) * microPerBPS,
		Affixes: affixes, BaseShare: int64(inst.BaseShare), SetID: string(inst.SetID), UniqueID: string(inst.UniqueID),
		OriginalOwnerID: owner, RuleVersion: res.FormulaVersion, SeedBranch: fmt.Sprintf("RNG_GEN/%d", genEvent)}, nil
}
