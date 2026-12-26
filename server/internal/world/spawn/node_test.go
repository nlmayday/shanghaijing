package spawn_test

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// nodeBuilder records the node of every template it builds.
type nodeBuilder struct {
	builder
	nodes *[]build.Node
}

func (b nodeBuilder) Monster(t spawn.Template, at geom.Pt) (entity.Entity, error) {
	*b.nodes = append(*b.nodes, t.Node)
	return b.builder.Monster(t, at)
}

var rangedTemplates = map[string]spawn.Template{
	"m101": {ID: "m101", Rank: "NORMAL_MELEE", Node: 1, NodeHi: 4, MoveSpeed: 3000},
	"m102": {ID: "m102", Rank: "NORMAL_MELEE", Node: 1, NodeHi: 4, MoveSpeed: 3000},
}

func spawnedNodes(t *testing.T, p spawn.Pool) []build.Node {
	t.Helper()
	var nodes []build.Node
	s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: rangedTemplates, Space: field{},
		Builder: nodeBuilder{nodes: &nodes}, Placement: testPlacement, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	for at := num.Millis(0); at < 1000; at += 50 {
		s.Step(at, ents)
	}
	if len(nodes) == 0 {
		t.Fatal("nothing spawned")
	}
	return nodes
}

// A pool's spawn node is the node its monsters are built at (10 §2: the
// spawn node is configured); without one they are born at node_lo. The
// panel, the corpse node (loot item level, cultivation realm) and the
// affix draw all read the built node.
func TestPoolSpawnNodeBuildsMonstersAtIt(t *testing.T) {
	for _, n := range spawnedNodes(t, testPool()) {
		if n != 1 {
			t.Fatalf("no spawn node: built at %d, want node_lo 1", n)
		}
	}
	p := testPool()
	p.Node = 3
	for _, n := range spawnedNodes(t, p) {
		if n != 3 {
			t.Fatalf("spawn node 3: built at %d", n)
		}
	}
	if rangedTemplates["m101"].Node != 1 {
		t.Fatal("the shared template was modified")
	}
}

// A spawn node outside a pool monster's [node_lo, node_hi] is refused.
func TestNewRejectsSpawnNodeOutsideTemplateRange(t *testing.T) {
	for _, n := range []build.Node{5, -1} {
		p := testPool()
		p.Node = n
		if _, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: rangedTemplates, Space: field{}, Builder: builder{}, Placement: testPlacement}); !errors.Is(err, spawn.ErrConfig) {
			t.Fatalf("spawn node %d accepted: %v", n, err)
		}
	}
}

// TemplatesFrom reads node_hi beside node_lo.
func TestTemplatesReadNodeRange(t *testing.T) {
	ts, err := spawn.TemplatesFrom([]map[string]any{{"id": "m1", "rank": "ELITE", "node_lo": int64(5), "node_hi": int64(8)}})
	if err != nil {
		t.Fatal(err)
	}
	if ts["m1"].Node != 5 || ts["m1"].NodeHi != 8 {
		t.Fatalf("template %+v", ts["m1"])
	}
}
