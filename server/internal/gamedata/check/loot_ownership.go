package check

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// ExtraLootOwnership: every loot profile names an ownership strategy the
// world registers (FIRST_HIT or CONTRIBUTION, ISS-290), a positive drop
// protection (protection_ms_ref, 10§12) and, for FIRST_HIT, a positive
// effective first-hit release window (first_hit_release_ms_ref, 10§7;
// ISS-291, P2-A12a).
const ExtraLootOwnership = "CFG-X-LOOT-OWNERSHIP"

const (
	lootProfilesTable = "loot/loot_profiles"
	ownershipFirstHit = "FIRST_HIT"
	fieldProtection   = "protection_ms_ref"
	fieldFirstHitRel  = "first_hit_release_ms_ref"
)

// lootOwnerships are the strategies world/loot can register.
var lootOwnerships = []string{ownershipFirstHit, "CONTRIBUTION"}

func lootOwnershipBatch() []Check {
	return []Check{
		{ID: ExtraLootOwnership, Title: "掉落配置的归属策略是 FIRST_HIT 或 CONTRIBUTION；归属保护时长为正；FIRST_HIT 行的有效首攻释放时长为正（10§7、§12，ISS-290、ISS-291）",
			Level: LevelBlocking, Domains: []string{"loot"}, Run: checkLootOwnership, Extra: true},
	}
}

func checkLootOwnership(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows(lootProfilesTable) {
		own := str(r.Data, "ownership")
		if !slices.Contains(lootOwnerships, own) {
			out = append(out, fail(ExtraLootOwnership, r, "/ownership", "ownership %q is not one of %v", own, lootOwnerships))
		}
		out = append(out, positiveMs(c, r, fieldProtection)...)
		if own == ownershipFirstHit {
			out = append(out, positiveMs(c, r, fieldFirstHitRel)...)
		}
	}
	return out
}

// positiveMs requires field to be a parameter reference resolving to a
// positive integer.
func positiveMs(c *Context, r gamedata.Row, field string) []Finding {
	ref := str(r.Data, field)
	if ref == "" {
		return []Finding{fail(ExtraLootOwnership, r, "/"+field, "%s is required", field)}
	}
	p, err := c.Snap.ResolveParam(ref)
	if err != nil {
		return nil // CFG-CHK-001 / CFG-CHK-016 report the dangling reference
	}
	if v, ok := p.Value.(int64); !ok || v <= 0 {
		return []Finding{fail(ExtraLootOwnership, r, "/"+field, "%s = %v must be a positive integer", field, p.Value)}
	}
	return nil
}
