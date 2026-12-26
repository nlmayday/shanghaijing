package bind

import "github.com/nlmayday/shanghaijing/server/internal/rules/build"

const (
	// spawnGroupsTable is the world spawn pool table.
	spawnGroupsTable = "world/spawn_groups"
	// SpawnNodeField is spawn_groups.spawn_node: the strength node the
	// pool's monsters are born at (02_requirements/10 §2: 怪物出生时由配置
	// 确定强度节点), within each monster's [node_lo, node_hi]
	// (CFG-CHK-025). Optional; without it they are born at node_lo.
	SpawnNodeField = "spawn_node"
)

// GroupSpawnNode reads a spawn_groups row's spawn_node; 0 when unset.
func GroupSpawnNode(group map[string]any) build.Node {
	n, _ := group[SpawnNodeField].(int64)
	return build.Node(n)
}

// ResolveSpawnNode is the node a monster of a pool is born at: the pool's
// spawn node when set (non-zero), else the template's node_lo. The world
// (world/spawn), shj-sim ttk and shj-lootcheck all resolve through it.
func ResolveSpawnNode(group, nodeLo build.Node) build.Node {
	if group != 0 {
		return group
	}
	return nodeLo
}

// SpawnAt is one active spawn pool naming a monster and the node the pool
// gives it.
type SpawnAt struct {
	Group string
	Node  build.Node
}

// SpawnNodesOf lists the active spawn_groups rows whose monster_pool names
// monster, in configuration order, each with the node it is born at there
// (nodeLo is the template's node_lo). Placed or not: a pool without a map
// is still the configured spawn node of its monsters.
func SpawnNodesOf(src Source, monster string, nodeLo build.Node) []SpawnAt {
	var out []SpawnAt
	for _, r := range src.ActiveRows(spawnGroupsTable) {
		for _, m := range asList(r["monster_pool"]) {
			if asString(m) == monster {
				out = append(out, SpawnAt{Group: asString(r["id"]), Node: ResolveSpawnNode(GroupSpawnNode(r), nodeLo)})
				break
			}
		}
	}
	return out
}
