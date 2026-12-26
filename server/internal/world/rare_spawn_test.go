package world

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// P2-A10 on the formal configuration: the qingqiu rare pool patrols the
// w01 route rare_qh_m106 (03_content/10 §5.1 稀有巡游: alive 1, return
// 25 m off the route; respawn.rare window), and its m106 spawns on a
// route vertex at its spawn node 3 (spawn_node, 总指挥 2026-12-26) with
// one affix from that node's legal pool (10 §6). siphon is banned only at
// node 1 (newbie_node_1), so it is legal here; the node-1 ban is covered by
// world/spawn TestRare* and world/affix.
func TestQingqiuRarePatrolsWithAffix(t *testing.T) {
	rt := formalRuntime(t, Options{})
	var p spawn.Pool
	for _, q := range rt.maps["w01"].pools {
		if q.ID == "qingqiu_rare" {
			p = q
		}
	}
	route, ok := rt.maps["w01"].in.Map.Route("rare_qh_m106")
	if p.ID == "" || !ok {
		t.Fatalf("w01 pool qingqiu_rare %v, route found %v", p.ID != "", ok)
	}
	if !slices.Equal(p.Monsters, []string{"m106"}) || p.AliveLimit != 1 || p.ReturnRadius != 25_000 ||
		!slices.Equal(p.Route, route) || len(p.Circles) != len(route) {
		t.Fatalf("pool %+v", p)
	}
	for seed := range uint64(20) {
		s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: rt.tpls, Space: rt.maps["w01"].in.Map,
			Builder: rt.factory, Placement: rt.place, Seed: seed + 1, Affixes: rt.affixes})
		if err != nil {
			t.Fatal(err)
		}
		ents := entity.NewTable()
		s.Step(0, ents)
		rares := aliveOf(ents, "qingqiu_rare")
		if len(rares) != 1 {
			t.Fatalf("seed %d: %d rares", seed, len(rares))
		}
		m := rares[0]
		if !slices.Contains(route, m.Move.Pos()) || len(m.Mob.Patrol) != len(route) || m.Mob.Affix == nil {
			t.Fatalf("seed %d: rare at %v patrol %d affix %v", seed, m.Move.Pos(), len(m.Mob.Patrol), m.Mob.Affix)
		}
		if n := m.Attrs.Anchors().Node; n != 3 || p.Node != 3 {
			t.Fatalf("seed %d: rare at node %d, pool spawn node %d, want 3", seed, n, p.Node)
		}
	}
}
