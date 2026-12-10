package check

import "testing"

// CFG-X-LOOT-OWNERSHIP (P2-A12a, ISS-291): every loot profile names an
// ownership strategy the world registers, a positive drop protection, and a
// FIRST_HIT profile a positive effective first-hit release window.

func lootOwnershipFixture(t *testing.T, protection, release int64) *fixture {
	f := newFixture(t).use("loot/loot_profiles")
	f.paramSet("loot", "LOOT-LOOT-PROFILES-V1", map[string]any{
		"weekly_rare_reward_cap":         p("_count", int64(2)),
		"ownership.protection_ms":        p("_ms", protection),
		"ownership.first_hit_release_ms": p("_ms", release),
		"ground.expiry_warning_lead_ms":  p("_ms", int64(30000)),
	})
	return f
}

func TestLootOwnershipPasses(t *testing.T) {
	mustPass(t, lootOwnershipFixture(t, 10000, 12000).run(ExtraLootOwnership))
}

func TestLootOwnershipNonPositiveValuesRejected(t *testing.T) {
	mustFail(t, lootOwnershipFixture(t, 0, 12000).run(ExtraLootOwnership), ExtraLootOwnership,
		"normal_field", "protection_ms_ref")
	mustFail(t, lootOwnershipFixture(t, 10000, 0).run(ExtraLootOwnership), ExtraLootOwnership,
		"normal_field", "first_hit_release_ms_ref")
}

func TestLootOwnershipMissingRefsRejected(t *testing.T) {
	f := lootOwnershipFixture(t, 10000, 12000)
	delete(f.row("loot/loot_profiles", 0), "first_hit_release_ms_ref")
	mustFail(t, f.run(ExtraLootOwnership), ExtraLootOwnership, "normal_field", "first_hit_release_ms_ref")

	f = lootOwnershipFixture(t, 10000, 12000)
	delete(f.row("loot/loot_profiles", 1), "protection_ms_ref")
	mustFail(t, f.run(ExtraLootOwnership), ExtraLootOwnership, "team_boss_instance", "protection_ms_ref")
}

func TestLootOwnershipUnknownStrategyRejected(t *testing.T) {
	f := lootOwnershipFixture(t, 10000, 12000)
	f.row("loot/loot_profiles", 0)["ownership"] = "LAST_HIT"
	mustFail(t, f.run(ExtraLootOwnership), ExtraLootOwnership, "normal_field", "LAST_HIT")
}

// Contribution profiles do not need a first-hit release window.
func TestLootOwnershipContributionNeedsNoRelease(t *testing.T) {
	f := lootOwnershipFixture(t, 10000, 12000)
	delete(f.row("loot/loot_profiles", 1), "first_hit_release_ms_ref")
	mustPass(t, f.run(ExtraLootOwnership))
}
