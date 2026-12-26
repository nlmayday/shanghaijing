package bind

import (
	"slices"
	"testing"
)

// A spawn group's spawn_node is the node its monsters are born at; without
// it they are born at the template's node_lo (02_requirements/10 §2).
func TestResolveSpawnNode(t *testing.T) {
	if n := ResolveSpawnNode(GroupSpawnNode(map[string]any{}), 1); n != 1 {
		t.Fatalf("no spawn_node: node %d, want node_lo 1", n)
	}
	if n := ResolveSpawnNode(GroupSpawnNode(map[string]any{"spawn_node": int64(3)}), 1); n != 3 {
		t.Fatalf("spawn_node 3: node %d", n)
	}
}

// SpawnNodesOf lists the active groups naming a monster, in configuration
// order, each with its resolved node; the simulations read it so their
// reports match the world.
func TestSpawnNodesOf(t *testing.T) {
	src := emptySource()
	src.tables["world/spawn_groups"] = []map[string]any{
		{"id": "band_a", "monster_pool": []any{"m101", "m102"}},
		{"id": "band_b", "monster_pool": []any{"m101", "m103"}, "spawn_node": int64(2)},
		{"id": "elite", "monster_pool": []any{"m104"}, "spawn_node": int64(3)},
	}
	got := SpawnNodesOf(src, "m101", 1)
	want := []SpawnAt{{Group: "band_a", Node: 1}, {Group: "band_b", Node: 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("m101: %v, want %v", got, want)
	}
	if got := SpawnNodesOf(src, "m105", 1); len(got) != 0 {
		t.Fatalf("m105 in no group: %v", got)
	}
}
