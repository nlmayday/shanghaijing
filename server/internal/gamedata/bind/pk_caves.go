package bind

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
)

// pkCaves binds pk.Caves from pk/caves (tier and region realm) joined with
// the tier's risk_collateral_rules row, which gives the minimum qualifying
// soul grade and the drop rate reference (12 §8). Row order is file order.
func pkCaves(c *bctx) ([]pk.CaveRule, error) {
	rows := c.src.ActiveRows("pk/caves")
	if len(rows) == 0 {
		c.gap("pk/caves 没有录入：pk.Caves 为空，风险接口列不出洞天抵押额")
		return nil, nil
	}
	tiers := map[string]map[string]any{}
	for _, row := range c.src.ActiveRows("pk/risk_collateral_rules") {
		tiers[asString(row["cave_tier"])] = row
	}
	res := Resolver{Src: c.src}
	out := make([]pk.CaveRule, 0, len(rows))
	for _, row := range rows {
		id, tier := asString(row["id"]), asString(row["cave_tier"])
		rule, ok := tiers[tier]
		if !ok {
			return nil, fmt.Errorf("pk/caves %s: no risk_collateral_rules row for tier %s", id, tier)
		}
		drop, err := res.Int(asString(rule["forfeit_roll_rate_ref"]))
		if err != nil {
			return nil, fmt.Errorf("pk/caves %s: %w", id, err)
		}
		out = append(out, pk.CaveRule{Cave: pk.CaveID(id), Tier: tier, Realm: build.RealmID(asString(row["region_realm"])),
			MinGrade: build.Grade(asString(rule["min_soul_quality"])), Drop: num.BPS(drop)})
	}
	return out, nil
}
