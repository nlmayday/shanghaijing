package bind

import (
	"fmt"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// CaveSoulRisk is one cave risk tier as the repair-cap check reads it: the
// wild-soul drop chance on death (08 §16; pk/scene_rules.soul_drop_rate_ref)
// and the lowest soul grade that qualifies for the cave (24 §5;
// pk/risk_collateral_rules.min_soul_quality).
type CaveSoulRisk struct {
	Tier     string
	DropRate num.BPS
	MinGrade build.Grade
}

// CaveSoulRisks lists the cave tiers by ascending drop rate.
func CaveSoulRisks(src Source) ([]CaveSoulRisk, error) {
	res := Resolver{Src: src}
	minGrade := map[string]build.Grade{}
	for _, r := range src.ActiveRows("pk/risk_collateral_rules") {
		minGrade[asString(r["cave_tier"])] = build.Grade(asString(r["min_soul_quality"]))
	}
	var out []CaveSoulRisk
	for _, s := range src.ActiveRows("pk/scene_rules") {
		tier, cave := caveScenes[asString(s["scene_type"])]
		if !cave {
			continue
		}
		rate, err := res.Int(asString(s["soul_drop_rate_ref"]))
		if err != nil {
			return nil, fmt.Errorf("pk/scene_rules %s: %w", asString(s["id"]), err)
		}
		g, ok := minGrade[tier]
		if !ok {
			return nil, fmt.Errorf("pk/risk_collateral_rules: no row for cave tier %s", tier)
		}
		out = append(out, CaveSoulRisk{Tier: tier, DropRate: num.BPS(rate), MinGrade: g})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("pk/scene_rules: no active cave scene")
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DropRate < out[j].DropRate })
	return out, nil
}
