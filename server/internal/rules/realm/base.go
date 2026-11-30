package realm

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// BaseStats are the base stats every character carries besides the bare
// body (02_requirements/05 §2.1): crit rate and multiplier
// (COMBAT-COMBAT-RULES-V1 crit.*) and MP_REGEN (class resource_rules
// base_regen_bps).
type BaseStats struct {
	CritRate num.BPS
	CritMult num.BPS
	MPRegen  num.BPS
}

// CharacterSources is a character's realm-and-class sources: the bare body
// of the class at the node (NakedSources) followed by the base stats. The
// world's realm provider and the simulator's bare body both use it.
func CharacterSources(p Params, node build.Node, class build.ClassID, b BaseStats) ([]attr.Source, error) {
	src, err := NakedSources(p, node, class)
	if err != nil {
		return nil, err
	}
	return append(src,
		baseSource("base.crit", attr.StatCritChance, int64(b.CritRate)),
		baseSource("base.crit_mult", attr.StatCritMult, int64(b.CritMult)),
		baseSource("base.mp_regen", attr.StatMPRegen, int64(b.MPRegen))), nil
}

func baseSource(id string, s attr.StatID, v int64) attr.Source {
	return attr.Source{ID: attr.SourceID(id), Stat: s, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: v}
}
