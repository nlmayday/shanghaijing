package econ

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// AssetType is valuation_rules.system_min_table.asset_type.
type AssetType string

// The four valued asset types; any other type is off the table.
const (
	AssetEquipment      AssetType = "EQUIPMENT"
	AssetSoul           AssetType = "SOUL"
	AssetRefineMaterial AssetType = "REFINE_MATERIAL"
	AssetSoulFragment   AssetType = "SOUL_FRAGMENT"
)

// Asset is a stack of one kind of asset to value from the table alone (no
// instance multipliers).
type Asset struct {
	Type  AssetType
	Grade build.Grade   // equipment and souls
	Realm build.RealmID // item realm, or soul_realm
	Qty   int64
}

// Valued is a valuation; OnTable is false for assets the table does not
// list, which have no system minimum valuation.
type Valued struct {
	Value   int64
	OnTable bool
}

// SystemMinValuation is the table value of an asset stack: equipment and
// souls ceil(base × r), materials ceil(base × r_item) per piece, fragments a
// flat value per piece (02_requirements/11 §7.6).
func SystemMinValuation(p Params, a Asset) (Valued, error) {
	if a.Qty <= 0 {
		return Valued{}, fmt.Errorf("%w: quantity %d", ErrBadInput, a.Qty)
	}
	v := p.Trade.Valuation
	var each int64
	var err error
	switch a.Type {
	case AssetEquipment:
		each, err = p.tableTimesR(v.Equipment, a.Grade, a.Realm)
	case AssetSoul:
		each, err = p.tableTimesR(v.Soul, a.Grade, a.Realm)
	case AssetRefineMaterial:
		each, err = p.timesR(v.MaterialBase, a.Realm)
	case AssetSoulFragment:
		each = v.SoulFragment
	default:
		return Valued{}, nil
	}
	if err != nil {
		return Valued{}, err
	}
	total, err := num.SafeMul(each, a.Qty)
	return Valued{Value: total, OnTable: true}, err
}

func (p Params) timesR(base int64, realm build.RealmID) (int64, error) {
	r, err := p.realm(realm)
	if err != nil {
		return 0, err
	}
	return r.Radicand.Scale(base, num.Ceil)
}

func (p Params) tableTimesR(rows []GradeAmount, g build.Grade, realm build.RealmID) (int64, error) {
	base, err := gradeAmount(rows, g)
	if err != nil {
		return 0, err
	}
	return p.timesR(base, realm)
}

// Valuation is max(7-day same-template median, system minimum), or the
// system minimum without samples. A market price never puts an off-table
// asset on the table (02_requirements/11 §7.6).
func Valuation(sysMin Valued, median7d int64, hasSample bool) Valued {
	if !sysMin.OnTable {
		return sysMin
	}
	if hasSample && median7d > sysMin.Value {
		return Valued{Value: median7d, OnTable: true}
	}
	return sysMin
}

func (p Params) realmOfNode(n build.Node) (RealmRow, error) {
	for _, r := range p.Realms {
		if n >= r.FirstNode && n <= r.LastNode {
			return r, nil
		}
	}
	return RealmRow{}, fmt.Errorf("%w: node %d", ErrUnknown, n)
}

// EquipmentMinValuation is an equipment instance's system minimum valuation:
// ceil(base × r_item), × set-or-unique, × top aptitude or natural limit,
// plus ceil(share × enhancement spirit stone invested)
// (02_requirements/11 §7.6).
func EquipmentMinValuation(p Params, inst build.EquipmentInstance) (int64, error) {
	v := p.Trade.Valuation
	r, err := p.realmOfNode(inst.Node)
	if err != nil {
		return 0, err
	}
	val, err := p.tableTimesR(v.Equipment, inst.Grade, r.Realm)
	if err != nil {
		return 0, err
	}
	mult := int64(1)
	if inst.SetID != "" || inst.UniqueID != "" {
		mult *= v.SetOrUniqueMult
	}
	switch {
	case inst.Aptitude >= v.NaturalLimitMin:
		mult *= v.NaturalLimitMult
	case inst.Aptitude >= v.TopAptitudeMin:
		mult *= v.TopAptitudeMult
	}
	if val, err = num.SafeMul(val, mult); err != nil {
		return 0, err
	}
	var invested int64
	for _, b := range inst.EnhanceBatches {
		if invested, err = num.SafeAdd(invested, b.SpiritStone); err != nil {
			return 0, err
		}
	}
	extra, err := v.EnhanceInvestShare.Apply(invested, num.Ceil)
	if err != nil {
		return 0, err
	}
	return num.SafeAdd(val, extra)
}

// SoulMinValuation is a soul instance's system minimum valuation:
// ceil(base × r_soul) by grade and soul_realm (02_requirements/11 §7.6).
func SoulMinValuation(p Params, inst build.SoulInstance) (int64, error) {
	return p.tableTimesR(p.Trade.Valuation.Soul, inst.Grade, inst.SoulRealm)
}

// Valuer answers valuation queries with fixed parameters.
type Valuer struct {
	p Params
}

// NewValuer binds parameters to a Valuer.
func NewValuer(p Params) Valuer { return Valuer{p: p} }

// MinQualifyingSoulValuation implements pk.QualifyingSoulValuer: the system
// minimum valuation of a wild soul of grade and soul_realm
// (02_requirements/11 §7.6; collateral, 02_requirements/12 §8).
func (v Valuer) MinQualifyingSoulValuation(grade build.Grade, realm build.RealmID) (int64, error) {
	return v.p.tableTimesR(v.p.Trade.Valuation.Soul, grade, realm)
}
