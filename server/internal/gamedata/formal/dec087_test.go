package formal

import (
	"slices"
	"strings"
	"testing"
)

// DEC-2026-087 (1): the G1 cycle parameters of master §5 and 23 §7.3 —
// G1 P50 is 25% of the realm stay clamped to 2–8 hours (minutes here).
func TestDEC087G1CycleParams(t *testing.T) {
	const set = "ECO-CYCLE-V1"
	wantInts(t, set, map[string]int64{
		"g1_stay_share_bps": 2500, // 停留的 25%
		"g1_lo_min":         120,  // 2 小时
		"g1_hi_min":         480,  // 8 小时
	})
	ps, _ := snap(t).ParamSet(set)
	for _, k := range []string{"g1_lo_min", "g1_hi_min"} {
		if ps.Params[k].Type != "_min" {
			t.Errorf("param:%s/%s type %q, want _min", set, k, ps.Params[k].Type)
		}
	}
}

// DEC-2026-087 (3): only the normal kill that yields an equipment instance
// loses 1 of the spirit-stone base (11 §4; master §3); every other tier
// enters 0.
func TestDEC087VendorDiscountOnlyNormal(t *testing.T) {
	const set = "LOOT-LOOT-PROFILES-V1"
	wantInts(t, set, map[string]int64{
		"normal.vendor_discount":      1,
		"rare.vendor_discount":        0,
		"elite.vendor_discount":       0,
		"cave_boss.vendor_discount":   0,
		"region_boss.vendor_discount": 0,
		"raid_boss.vendor_discount":   0,
	})
}

// DEC-2026-087 (2): cooldown group names are the registered upper-case
// groups (cooldown.cdr_exempt_groups spells them so).
func TestDEC087CooldownGroupsUpperCase(t *testing.T) {
	registered := strs(valueOf(t, "SKILL-SKILLS-V1", "cooldown.cdr_exempt_groups"))
	check := func(where, g string) {
		if g != strings.ToUpper(g) || !slices.Contains(registered, g) {
			t.Errorf("%s: cooldown group %q is not a registered upper-case group %v", where, g, registered)
		}
	}
	for _, r := range table(t, "set/effects") {
		if g := str(r["cooldown_group"]); g != "" {
			check("set/effects "+str(r["id"]), g)
		}
	}
	for _, r := range table(t, "affix/exclusions") {
		for _, g := range strs(r["conflict_cooldown_groups"]) {
			check("affix/exclusions "+str(r["id"]), g)
		}
	}
}
