package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// A w01 band with spawn node n (02_requirements/10 §2: the spawn node is
// configured; 总指挥 2026-12-26) builds its monsters at n: the node anchors
// are n's, so the panel is the monster model at n, and the corpse node the
// loot plan freezes (scene lootDied: Attrs.Anchors().Node) — which picks the
// cultivation and stone realm and the equipment item level — is n too.
func TestBandSpawnNodeDrivesPanelAndLootNode(t *testing.T) {
	m, pools, tpl, f := w01Spawn(t)
	var band spawn.Pool
	for _, p := range pools {
		if p.ID == "qingqiu_b_normal" {
			band = p
		}
	}
	if band.ID == "" {
		t.Fatal("no qingqiu_b_normal pool")
	}
	for _, node := range []build.Node{2, 4} {
		band.Node = node
		sp, err := spawn.New(spawn.Config{Pools: []spawn.Pool{band}, Templates: tpl, Space: m, Builder: f,
			Placement: spawn.Placement{Clearance: 1000, SafeMargin: 18_000, Attempts: 32}, Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		ents := entity.NewTable()
		for at := num.Millis(0); at < 5_000; at += 50 {
			sp.Step(at, ents)
		}
		an, err := realm.Anchors(f.Realm, node)
		if err != nil {
			t.Fatal(err)
		}
		lo, _ := realm.Anchors(f.Realm, 1)
		n := 0
		for _, e := range ents.All() {
			if e.Kind != entity.Monster {
				continue
			}
			n++
			model, err := matrix.MonsterPanel(f.Matrix, e.Profile.Rank, an)
			if err != nil {
				t.Fatal(err)
			}
			atLo, _ := matrix.MonsterPanel(f.Matrix, e.Profile.Rank, lo)
			hp, _ := e.Stats.Get(attr.StatHPMax)
			if e.Attrs.Anchors().Node != node || hp != model.HP || e.Combat.HP != model.HP || hp <= atLo.HP {
				t.Fatalf("spawn node %d: %s anchors node %d hp %d, model at node %d hp %d (node_lo hp %d)",
					node, e.Template, e.Attrs.Anchors().Node, hp, node, model.HP, atLo.HP)
			}
		}
		if n == 0 {
			t.Fatalf("spawn node %d: nothing spawned", node)
		}
	}
}

// 总指挥 2026-12-26: the field bands of w01 and w02 spawn at the node of
// their ring (03_content/10 §3.1/§3.2 three rings from the camp outwards;
// 02_requirements/10 §2), not all at the region's node_lo. Tutorial, dev and
// region boss pools keep node_lo.
func TestFormalBandSpawnNodes(t *testing.T) {
	want := map[string]build.Node{
		"qingqiu_a_normal": 1, "qingqiu_b_normal": 2, "qingqiu_c_normal": 3, "qingqiu_elite": 2, "qingqiu_rare": 3,
		"qingqiu_train_dev": 0, "qingqiu_brute_dev": 0, "qingqiu_tutorial": 0, "qingqiu_region_boss": 0,
		"heishui_a_normal": 5, "heishui_b_normal": 6, "heishui_c_normal": 7, "heishui_region_boss": 0,
	}
	_, w01, _, _ := w01Spawn(t)
	_, w02, _, _ := w02Spawn(t)
	seen := 0
	for _, p := range append(append([]spawn.Pool{}, w01...), w02...) {
		n, ok := want[p.ID]
		if !ok {
			continue
		}
		seen++
		if p.Node != n {
			t.Errorf("pool %s: spawn node %d, want %d", p.ID, p.Node, n)
		}
	}
	if seen < 10 {
		t.Fatalf("only %d of the pools loaded", seen)
	}
}
