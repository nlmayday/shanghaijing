package check

import "fmt"

const (
	worldRuntimeSet        = "WORLD-RUNTIME-V1"
	hpRegenLowRealmNodeKey = "world_runtime.hp_regen_low_realm_max_node"
	realmNodesTable        = "realm/realm_nodes"
)

// checkHPRegenRealm is CFG-X-HP-REGEN-REALM (ISS-360, 总指挥 2026-12-27):
// the low realm HP recovery bonus covers nodes 1 to
// world_runtime.hp_regen_low_realm_max_node, which must not pass the
// highest active node_id of realm/realm_nodes (0 turns the bonus off). A
// missing key is the parameter-set Schema's finding; without realm nodes
// there is nothing to compare.
func checkHPRegenRealm(c *Context) []Finding {
	ps, ok := c.Snap.ParamSet(worldRuntimeSet)
	if !ok || ps.Status == "deprecated" || ps.Status == "disabled" {
		return nil
	}
	maxNode, ok := paramInt(ps, hpRegenLowRealmNodeKey)
	if !ok {
		return nil
	}
	var top int64
	for _, r := range c.Snap.ActiveRows(realmNodesTable) {
		if n, ok := r["node_id"].(int64); ok {
			top = max(top, n)
		}
	}
	if top == 0 || maxNode <= top {
		return nil
	}
	return []Finding{{Check: ExtraHPRegenRealm, File: "world/params/" + worldRuntimeSet + ".yaml", Row: worldRuntimeSet,
		Path: "/params/" + hpRegenLowRealmNodeKey, Blocking: true,
		Message: fmt.Sprintf("%s = %d is beyond the highest %s node_id %d (ISS-360)", hpRegenLowRealmNodeKey, maxNode, realmNodesTable, top)}}
}
