package check

import "testing"

// ISS-360 (总指挥 2026-12-27): world_runtime.hp_regen_low_realm_max_node
// names a realm node that exists in realm/realm_nodes (0 turns the bonus
// off); data-check rejects a cap beyond the highest node.

func hpRegenRealmFixture(t *testing.T, maxNode int64) *fixture {
	f := newFixture(t)
	p1s02Params(f)
	realmsAndNodes(f) // nodes 1..20
	f.params["world/params/WORLD-RUNTIME-V1.yaml"]["params"].(map[string]any)["world_runtime.hp_regen_low_realm_max_node"] = p("_count", maxNode)
	return f
}

func TestHPRegenRealmCapInsideNodes(t *testing.T) {
	for _, n := range []int64{0, 4, 20} {
		mustPass(t, hpRegenRealmFixture(t, n).run(ExtraHPRegenRealm))
	}
}

func TestHPRegenRealmCapBeyondNodesRejected(t *testing.T) {
	f := hpRegenRealmFixture(t, 21)
	mustFail(t, f.run(ExtraHPRegenRealm), ExtraHPRegenRealm, "world_runtime.hp_regen_low_realm_max_node", "21", "20")
	if rep := f.report(); !rep.Blocking() {
		t.Error("full registry did not block")
	}
}

func TestHPRegenRealmNoRuntimeSetPasses(t *testing.T) {
	mustPass(t, newFixture(t).run(ExtraHPRegenRealm))
}
