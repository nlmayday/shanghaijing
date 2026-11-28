package bind

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Overflow rules of combat_rules.attribute_caps that carry cap structure
// (06_data/04 §5.4; 02_requirements/05 §10).
const (
	overflowOutOfCombat = "TRUNCATE_OUT_OF_COMBAT"
	overflowNoPermanent = "NO_PERMANENT_SOURCE"
	overflowMin100      = "TRUNCATE_MIN_100"
	// conditionOutOfCombat is the condition tag of the out-of-combat row.
	conditionOutOfCombat attr.ConditionTag = "OUT_OF_COMBAT"
)

// capBasis is the anchor a cap is measured against (02_requirements/05
// §10.1, §10.3): attack, HP and defense caps and the flat armor break and
// penetration caps are basis points of the node anchor; every other cap is
// in the stat's own unit. The table has no basis column, so the structure
// lives here; the values come from the parameter set.
func capBasis(s attr.StatID) attr.CapBasis {
	switch s {
	case attr.StatAtkAverage:
		return attr.CapAttackAnchor
	case attr.StatHPMax:
		return attr.CapHPAnchor
	case attr.StatDef, attr.StatFlatArmorBreak, attr.StatFlatPen:
		return attr.CapDefenseAnchor
	}
	return attr.CapAbsolute
}

// bindAttr reads combat_rules (attribute caps, attack spread) and the effect
// table (authorised independent multipliers).
func bindAttr(c *bctx) (attr.Params, error) {
	row, err := oneRow(c.src, "combat/combat_rules")
	if err != nil {
		return attr.Params{}, err
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	p := attr.Params{
		FormulaVersion: r.str("formula_version"),
		CapVersion:     asString(row["id"]),
		AttackSpread:   num.BPS(r.ref("attack_spread_bps_ref")),
	}
	seenAvg := false
	for _, e := range r.list("attribute_caps") {
		m := asMap(e)
		stat := attr.StatID(asString(m["stat_id"]))
		if stat == attr.StatAtkMin || stat == attr.StatAtkMax {
			// Both rows cap the average attack (§10.1) through one parameter.
			if seenAvg {
				continue
			}
			seenAvg, stat = true, attr.StatAtkAverage
		}
		rule := asString(m["overflow_rule"])
		sc := attr.StatCap{
			Stat:      stat,
			Basis:     capBasis(stat),
			Permanent: r.intRef(asString(m["soft_cap_ref"])),
			Combat:    r.intRef(asString(m["hard_cap_ref"])),
		}
		switch rule {
		case overflowOutOfCombat:
			sc.Condition = conditionOutOfCombat
		case overflowNoPermanent:
			sc.NoPermanentSource = true
		case overflowMin100:
			sc.Min = num.BPSScale // the multiplier never goes below 100%
		}
		p.Caps = append(p.Caps, sc)
	}
	for _, e := range c.src.ActiveRows("skill/effects") {
		if e["independent_multiplier"] == true {
			p.AuthorisedMultipliers = append(p.AuthorisedMultipliers, attr.Group(asString(e["id"])))
		}
	}
	return p, r.err
}
