package bind

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
)

// caveTable is the cave list of CFG-WORLD (DEC-2026-101; 06_data/04 §8.2).
const caveTable = "world/caves"

// pkCaves binds pk.Caves from world/caves (map_id, tier and region realm)
// joined with the tier's risk_collateral_rules row, which gives the minimum
// qualifying soul grade and the drop rate reference (12 §8). Row order is
// file order; the cave ID is the cave's map_id.
func pkCaves(c *bctx) ([]pk.CaveRule, error) {
	rows := c.src.ActiveRows(caveTable)
	if len(rows) == 0 {
		c.gap(caveTable + " 没有录入：pk.Caves 为空，风险接口列不出洞天抵押额")
		return nil, nil
	}
	tiers := map[string]map[string]any{}
	for _, row := range c.src.ActiveRows("pk/risk_collateral_rules") {
		tiers[asString(row["cave_tier"])] = row
	}
	res := Resolver{Src: c.src}
	out := make([]pk.CaveRule, 0, len(rows))
	for _, row := range rows {
		id, tier := asString(row["map_id"]), asString(row["cave_tier"])
		rule, ok := tiers[tier]
		if !ok {
			return nil, fmt.Errorf("%s %s: no risk_collateral_rules row for tier %s", caveTable, id, tier)
		}
		drop, err := res.Int(asString(rule["forfeit_roll_rate_ref"]))
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", caveTable, id, err)
		}
		out = append(out, pk.CaveRule{Cave: pk.CaveID(id), Tier: tier, Realm: build.RealmID(asString(row["region_realm"])),
			MinGrade: build.Grade(asString(rule["min_soul_quality"])), Drop: num.BPS(drop)})
	}
	return out, nil
}
