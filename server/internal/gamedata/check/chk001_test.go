package check

import "testing"

// CFG-CHK-001: object references (x-target, x-target-key), parameter
// references (data/README.md §6 steps 2–3) and column references.

func refsFixture(t *testing.T) *fixture {
	return newFixture(t).use("realm/realms", "realm/realm_nodes")
}

func TestRefsPass(t *testing.T) {
	mustPass(t, refsFixture(t).run("CFG-CHK-001"))
}

func TestRefsMissingTarget(t *testing.T) {
	f := refsFixture(t)
	f.row("realm/realm_nodes", 0)["realm_id"] = "nowhere"
	mustFail(t, f.run("CFG-CHK-001"), "CFG-CHK-001", "nowhere", "realm/realms", "/realm_id")
}

func TestRefsWrongType(t *testing.T) {
	f := refsFixture(t)
	f.row("realm/realm_nodes", 0)["realm_id"] = "node_04" // a realm_nodes id, not a realm
	mustFail(t, f.run("CFG-CHK-001"), "CFG-CHK-001", "type", "realm/realm_nodes")
}

func TestRefsByBusinessKey(t *testing.T) {
	f := newFixture(t).use("eco/currencies", "pk/bounty_rules")
	for _, fd := range f.run("CFG-CHK-001") {
		if fd.Path == "/escrow_currency" {
			t.Fatalf("business-key reference not resolved: %s", fd)
		}
	}
	f.row("eco/currencies", 0)["currency_id"] = "XUAN_JADE"
	mustFail(t, f.run("CFG-CHK-001"), "CFG-CHK-001", "/escrow_currency", "SPIRIT_STONE", "currency_id")
}

func TestRefsEmptyTargetTableWarnsInDevBlocksInRelease(t *testing.T) {
	f := newFixture(t).use("set/unique_items") // slot_id → item/slots, not loaded
	fs := f.run("CFG-CHK-001")
	mustPass(t, fs)
	found := false
	for _, fd := range fs {
		if fd.Path == "/slot_id" && !fd.Blocking {
			found = true
		}
	}
	if !found {
		t.Fatalf("no warning for references into the empty item/slots:\n%s", findingsText(fs))
	}
	ctx := f.context()
	ctx.Release = true
	mustFail(t, checkRefs(ctx), "CFG-CHK-001", "item/slots")
}

func sourcesFixture(t *testing.T, setReplace, uniqueReplace string) *fixture {
	f := newFixture(t).use("set/sources")
	f.paramSet("loot", "LOOT-LOOT-PROFILES-V1", map[string]any{
		"set_replace_rate_bps":    map[string]any{"type": setReplace, "value": int64(1000)},
		"unique_replace_rate_bps": map[string]any{"type": uniqueReplace, "value": int64(500)},
	})
	return f
}

func TestParamRefsResolve(t *testing.T) {
	mustPass(t, sourcesFixture(t, "_bps", "_bps").run("CFG-CHK-001"))
}

func TestParamRefWrongType(t *testing.T) {
	f := sourcesFixture(t, "_bps", "_ms")
	mustFail(t, f.run("CFG-CHK-001"), "CFG-CHK-001", "unique_replace_rate_bps", "_ms", "_bps")
}

func TestParamRefMissingSetOrKey(t *testing.T) {
	f := sourcesFixture(t, "_bps", "_bps")
	f.row("set/sources", 0)["set_replace_rate_bps_ref"] = "param:LOOT-NOPE-V1/x"
	f.row("set/sources", 0)["unique_replace_rate_bps_ref"] = "param:LOOT-LOOT-PROFILES-V1/missing_bps"
	fs := f.run("CFG-CHK-001")
	mustFail(t, fs, "CFG-CHK-001", "LOOT-NOPE-V1")
	mustFail(t, fs, "CFG-CHK-001", "missing_bps")
}

func TestParamRefDeprecatedSet(t *testing.T) {
	f := sourcesFixture(t, "_bps", "_bps")
	f.params["loot/params/LOOT-LOOT-PROFILES-V1.yaml"]["meta"].(map[string]any)["status"] = "deprecated"
	mustFail(t, f.run("CFG-CHK-001"), "CFG-CHK-001", "deprecated")
}

func TestColumnRefs(t *testing.T) {
	f := newFixture(t).use("prod/salvage_rules")
	mustPass(t, f.run("CFG-CHK-001"))
	f.row("prod/salvage_rules", 0)["slot_weight"] = "col:item/slots/nope"
	f.row("prod/salvage_rules", 0)["grade_q"] = "col:item/nothere/base_multiplier_fp"
	fs := f.run("CFG-CHK-001")
	mustFail(t, fs, "CFG-CHK-001", "nope")
	mustFail(t, fs, "CFG-CHK-001", "item/nothere")
}
