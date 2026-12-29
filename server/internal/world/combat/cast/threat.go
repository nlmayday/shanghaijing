package cast

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// threatFactorKey is classes.skill_hit_threat_factor_fp: the factor the
// threat of a class's skill hits is multiplied by (02_requirements/10 §4:
// 镇岳 ×3; P2-A06). Omitted means 1.
const threatFactorKey = "skill_hit_threat_factor_fp"

// classThreatFactors reads each class's skill hit threat factor.
func classThreatFactors(src bind.Source) (map[string]num.RatioFP, error) {
	out := map[string]num.RatioFP{}
	for _, row := range src.ActiveRows("class/classes") {
		v, ok := row[threatFactorKey]
		if !ok || v == nil {
			continue
		}
		f := i64(v)
		if f < 0 {
			return nil, fmt.Errorf("cast: book: class %s %s %d is negative", str(row["class_id"]), threatFactorKey, f)
		}
		out[str(row["class_id"])] = num.RatioFP(f)
	}
	return out, nil
}

// HitThreatFactor is the threat factor of a hit of a skill owned by class
// owner (skills.class_owner; monsters and souls have none): 1 unless the
// class row sets one.
func (b *Book) HitThreatFactor(owner string) num.RatioFP {
	if f, ok := b.threat[owner]; ok {
		return f
	}
	return num.RatioOne
}
