package check

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// CFG-CHK-006, 013, 016, 020, 021, 023, 024 and the three extra checks.

func lootFixture(t *testing.T) *fixture {
	return newFixture(t).use("loot/quality_pools", "loot/loot_profiles", "loot/source_filters", "soul/soul_quality_pools")
}

func TestLootPoolsPass(t *testing.T) {
	mustPass(t, lootFixture(t).run("CFG-CHK-006"))
}

func TestLootPoolZeroAfterFilter(t *testing.T) {
	f := lootFixture(t)
	// normal_field's filter caps NORMAL monsters at bao; leave only xian/shen.
	f.row("loot/quality_pools", 0)["quality_weights"] = map[string]any{"fan": int64(0), "ling": int64(0), "bao": int64(0), "xian": int64(5), "shen": int64(0)}
	mustFail(t, f.run("CFG-CHK-006"), "CFG-CHK-006", "normal_field", "bao")
}

func TestLootPoolAllZero(t *testing.T) {
	f := lootFixture(t)
	f.row("soul/soul_quality_pools", 0)["quality_weights"] = map[string]any{"fan": int64(0), "ling": int64(0), "bao": int64(0), "xian": int64(0), "shen": int64(0)}
	mustFail(t, f.run("CFG-CHK-006"), "CFG-CHK-006", "sum to 0")
}

func TestLootWeightNotInteger(t *testing.T) {
	f := lootFixture(t)
	f.row("loot/quality_pools", 1)["quality_weights"].(map[string]any)["bao"] = yamlx.Decimal("55.5")
	mustFail(t, f.run("CFG-CHK-006"), "CFG-CHK-006", "integer", "bao")
}

func TestLootNegativeRolls(t *testing.T) {
	f := lootFixture(t)
	f.row("loot/loot_profiles", 1)["death_roll_count"] = int64(-1)
	mustFail(t, f.run("CFG-CHK-006"), "CFG-CHK-006", "death_roll_count", "-1")
}

func TestIdentityDevSnapshotDoesNotBlock(t *testing.T) {
	mustPass(t, newFixture(t).use("realm/realms").run("CFG-CHK-013"))
}

func releaseFixture(t *testing.T) *fixture {
	f := newFixture(t).use("realm/realms")
	f.release = map[string]any{"config_version": "CV-20261128-01", "effective_at": "2026-11-28T00:00:00Z",
		"change_id": "CHG-1", "approval_ids": []any{"APR-1", "APR-2"}, "change_levels": []any{"C1"}}
	return f
}

func TestIdentityRelease(t *testing.T) {
	f := releaseFixture(t)
	ctx := f.context()
	ctx.Release, ctx.IssuingValidation = true, true
	mustPass(t, checkIdentity(ctx))

	ctx.IssuingValidation = false // a loader in release mode needs validation_id
	mustFail(t, checkIdentity(ctx), "CFG-CHK-013", "validation_id")

	id := ctx.Snap.Identity()
	id.ValidationID = "VAL-" + id.ConfigHash[:12] + "-20261128T040000Z"
	ctx.Snap = ctx.Snap.WithIdentity(id)
	mustPass(t, checkIdentity(ctx))

	id.ValidationID = "VAL-000000000000-20261128T040000Z"
	ctx.Snap = ctx.Snap.WithIdentity(id)
	mustFail(t, checkIdentity(ctx), "CFG-CHK-013", "validation_id", "config_hash")
}

func TestIdentityReleaseMissingFields(t *testing.T) {
	f := releaseFixture(t)
	delete(f.release, "change_id")
	f.release["approval_ids"] = []any{}
	ctx := f.context()
	ctx.Release, ctx.IssuingValidation = true, true
	fs := checkIdentity(ctx)
	mustFail(t, fs, "CFG-CHK-013", "change_id")
	mustFail(t, fs, "CFG-CHK-013", "approval_ids")

	id := ctx.Snap.Identity()
	id.ConfigHash = ""
	ctx.Snap = ctx.Snap.WithIdentity(id)
	mustFail(t, checkIdentity(ctx), "CFG-CHK-013", "config_hash")
}

func TestIdentityReleaseFileImpliesReleaseMode(t *testing.T) {
	f := releaseFixture(t)
	delete(f.release, "change_id")
	mustFail(t, f.run("CFG-CHK-013"), "CFG-CHK-013", "change_id")
}

func paramOnlyFixture(t *testing.T) *fixture {
	f := newFixture(t).use("realm/auto_battle_rules")
	params := map[string]any{}
	for _, k := range []string{"account_daily_budget", "settlement_tick", "cultivation_rate", "spirit_rate", "material_rate",
		"equipment_roll_rate", "allowed_scene", "forbidden_scene", "stop_reasons"} {
		params[k] = map[string]any{"type": "_count", "value": int64(1)}
	}
	f.paramSet("realm", "AUTO-BATTLE-V1", params)
	return f
}

func TestParamOnlyPass(t *testing.T) {
	mustPass(t, paramOnlyFixture(t).run("CFG-CHK-016"))
}

func TestParamOnlyLiteral(t *testing.T) {
	f := paramOnlyFixture(t)
	f.row("realm/auto_battle_rules", 0)["spirit_rate_ref"] = int64(5)
	mustFail(t, f.run("CFG-CHK-016"), "CFG-CHK-016", "auto_battle_v1", "/spirit_rate_ref")
}

func TestParamOnlyUnresolved(t *testing.T) {
	f := paramOnlyFixture(t)
	f.row("realm/auto_battle_rules", 0)["spirit_rate_ref"] = "param:AUTO-BATTLE-V1/nope"
	mustFail(t, f.run("CFG-CHK-016"), "CFG-CHK-016", "nope")
}

func TestParamOnlyMixedVersions(t *testing.T) {
	f := paramOnlyFixture(t)
	f.paramSet("realm", "AUTO-BATTLE-V2", map[string]any{"spirit_rate": map[string]any{"type": "_count", "value": int64(2)}})
	f.row("realm/auto_battle_rules", 0)["spirit_rate_ref"] = "param:AUTO-BATTLE-V2/spirit_rate"
	mustFail(t, f.run("CFG-CHK-016"), "CFG-CHK-016", "AUTO-BATTLE-V2", "param_version")
}

func poolCoverageFixture(t *testing.T) *fixture {
	f := newFixture(t).use("affix/affix_roll_tables", "affix/affixes", "item/slots")
	_, tg, _ := repo(t)
	f.gen("loot/quality_pools", "pool", len(tg.QualityPoolSourceTypes), func(i int, r map[string]any) {
		r["pool_source"] = tg.QualityPoolSourceTypes[i]
	})
	f.row("affix/affixes", 0)["eligible_slots"] = []any{"weapon", "robe"}
	return f
}

func TestPoolCoveragePass(t *testing.T) {
	mustPass(t, poolCoverageFixture(t).run("CFG-CHK-020"))
}

func TestPoolCoverageMissingSourceType(t *testing.T) {
	f := poolCoverageFixture(t)
	f.setRows("loot/quality_pools", f.rows("loot/quality_pools")[1:])
	mustFail(t, f.run("CFG-CHK-020"), "CFG-CHK-020", "NORMAL_FIELD", "missing")
}

func TestPoolCoverageDuplicateSourceType(t *testing.T) {
	f := poolCoverageFixture(t)
	f.row("loot/quality_pools", 1)["pool_source"] = "NORMAL_FIELD"
	mustFail(t, f.run("CFG-CHK-020"), "CFG-CHK-020", "NORMAL_FIELD", "2 rows")
}

func TestPoolCoverageAffixTableMissingQuality(t *testing.T) {
	f := poolCoverageFixture(t)
	r := f.row("affix/affix_roll_tables", 0)
	r["affix_tier_table"] = r["affix_tier_table"].([]any)[:4]
	mustFail(t, f.run("CFG-CHK-020"), "CFG-CHK-020", "affix_tier_table", "shen")
}

func TestPoolCoverageSlotWithoutFamily(t *testing.T) {
	f := poolCoverageFixture(t)
	f.row("affix/affixes", 0)["eligible_slots"] = []any{"weapon"}
	mustFail(t, f.run("CFG-CHK-020"), "CFG-CHK-020", "robe", "family")
}

func prodFixture(t *testing.T) *fixture {
	return newFixture(t).use("prod/inherit_rules", "prod/craft_recipes", "prod/salvage_rules", "loot/loot_profiles")
}

func TestProductionPass(t *testing.T) {
	mustPass(t, prodFixture(t).run("CFG-CHK-021"))
}

func TestProductionRules(t *testing.T) {
	cases := []struct {
		table, field string
		value        any
	}{
		{"prod/inherit_rules", "direction", "ANY"},
		{"prod/craft_recipes", "output_node", "MAX_INPUT"},
		{"prod/salvage_rules", "entitlement_output", int64(1)},
	}
	for _, c := range cases {
		f := prodFixture(t)
		f.row(c.table, 0)[c.field] = c.value
		mustFail(t, f.run("CFG-CHK-021"), "CFG-CHK-021", c.field)
	}
	f := prodFixture(t)
	f.row("loot/loot_profiles", 1)["party_scale"].(map[string]any)["basis"] = "ENTRY_COUNT"
	mustFail(t, f.run("CFG-CHK-021"), "CFG-CHK-021", "team_boss_instance", "ELIGIBLE_COUNT")
}

func accountsFixture(t *testing.T) *fixture {
	return newFixture(t).use("realm/cultivation_sources", "realm/catchup")
}

func TestAccountsPass(t *testing.T) {
	mustPass(t, accountsFixture(t).run("CFG-CHK-023"))
}

func TestAccountsSharedOrWrong(t *testing.T) {
	f := accountsFixture(t)
	f.row("realm/cultivation_sources", 0)["budget_id"] = "CULT-CATCHUP"
	mustFail(t, f.run("CFG-CHK-023"), "CFG-CHK-023", "kill", "CULT-CATCHUP")

	f = accountsFixture(t)
	f.row("realm/cultivation_sources", 1)["offline_meditation"].(map[string]any)["budget_id"] = "CULT-KILL"
	mustFail(t, f.run("CFG-CHK-023"), "CFG-CHK-023", "offline", "CULT-OFFLINE")

	f = accountsFixture(t)
	f.row("realm/catchup", 0)["budget_id"] = "CULT-OFFLINE"
	mustFail(t, f.run("CFG-CHK-023"), "CFG-CHK-023", "CULT-CATCHUP")
}

func valuationFixture(t *testing.T) *fixture {
	f := newFixture(t).use("eco/valuation_rules")
	_, tg, _ := repo(t)
	var table []any
	for _, a := range tg.ValuationAssetTypes {
		for _, q := range tg.Qualities {
			table = append(table, map[string]any{"asset_type": a, "quality_id": q, "base_ref": "param:ECO-VALUATION-RULES-V1/x",
				"r_source": "NONE", "rounding": "CEIL"})
		}
	}
	f.row("eco/valuation_rules", 0)["system_min_table"] = table
	return f
}

func TestValuationPass(t *testing.T) {
	mustPass(t, valuationFixture(t).run("CFG-CHK-024"))
}

func TestValuationMissingQuality(t *testing.T) {
	f := valuationFixture(t)
	r := f.row("eco/valuation_rules", 0)
	r["system_min_table"] = r["system_min_table"].([]any)[:19]
	mustFail(t, f.run("CFG-CHK-024"), "CFG-CHK-024", "SOUL_FRAGMENT", "shen")
}

func TestValuationOffTableAllowsDirectTrade(t *testing.T) {
	f := valuationFixture(t)
	f.row("eco/valuation_rules", 0)["off_table_action"].(map[string]any)["direct_trade"] = "ALLOW"
	mustFail(t, f.run("CFG-CHK-024"), "CFG-CHK-024", "direct_trade", "DENY")
}

func TestTriggerCycle(t *testing.T) {
	f := newFixture(t).use("skill/effects")
	mustPass(t, f.run(ExtraTriggerCycle))
	// A damage effect fired on hit that may trigger again reaches itself.
	r := f.row("skill/effects", 0)
	r["trigger"] = map[string]any{"event": "HIT", "icd_ms": int64(1000)}
	r["can_trigger"] = true
	mustFail(t, f.run(ExtraTriggerCycle), ExtraTriggerCycle, "poison_dot_bcd_a1")
}

func TestSafetyThreshold(t *testing.T) {
	f := newFixture(t).use("realm/realm_nodes")
	mustPass(t, f.run(ExtraSafety))
	f.row("realm/realm_nodes", 1)["base_hp"] = int64(9_000_000_000_000_001)
	mustFail(t, f.run(ExtraSafety), ExtraSafety, "node_04", "/base_hp")
}
