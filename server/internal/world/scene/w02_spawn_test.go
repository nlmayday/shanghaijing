package scene_test

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

var w02World struct {
	once      sync.Once
	m         *mapdata.Map
	pools     []spawn.Pool
	templates map[string]spawn.Template
	factory   spawn.Factory
	err       error
}

// w02Spawn loads w02 (baked in process) with its spawn pools from the formal
// configuration (production scope) and the monster factory.
func w02Spawn(tb testing.TB) (*mapdata.Map, []spawn.Pool, map[string]spawn.Template, spawn.Factory) {
	tb.Helper()
	w := &w02World
	w.once.Do(func() {
		w.err = func() error {
			data := filepath.Join("..", "..", "..", "..", "data")
			reg, err := schema.Load(filepath.Join(data, "schema"))
			if err != nil {
				return err
			}
			snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(epoch)}).Load(filepath.Join(data, "config"))
			if err != nil {
				return err
			}
			src, err := os.ReadFile(filepath.Join(data, "maps", "w02", "map.yaml"))
			if err != nil {
				return err
			}
			res, err := mapbake.Bake(src, mapbake.Rules{})
			if err != nil {
				return err
			}
			sc, err := mapdata.SceneOf(snap, "w02")
			if err != nil {
				return err
			}
			if w.m, err = mapdata.Load(res.Bake, mapdata.Options{Scene: sc, Source: src}); err != nil {
				return err
			}
			if w.pools, err = spawn.PoolsFrom(snap, "w02", w.m, "production"); err != nil {
				return err
			}
			if w.templates, err = spawn.TemplatesFrom(snap.Rows("monster/monster_templates")); err != nil {
				return err
			}
			b := bind.Bind(snap)
			var mx matrix.Params
			if mx, _, err = bind.Matrix(snap, b.Attr.Params); err != nil {
				return err
			}
			w.factory = spawn.Factory{Matrix: mx, Realm: b.Realm.Params}
			return nil
		}()
	})
	if w.err != nil {
		tb.Fatal(w.err)
	}
	return w.m, w.pools, w.templates, w.factory
}

// The three normal bands of w02 (white-box SP-BS-A/B/C: M201/M202, M201/M203,
// M202/M203) come from spawn_groups like w01's: 18 fixed 1 m points, one per
// point, 12 alive, 8–12 s, 1800 per hour, 20 m home radius.
func TestW02SpawnPools(t *testing.T) {
	_, pools, _, _ := w02Spawn(t)
	want := []struct {
		id       string
		monsters []string
	}{
		{"heishui_a_normal", []string{"m201", "m202"}},
		{"heishui_b_normal", []string{"m201", "m203"}},
		{"heishui_c_normal", []string{"m202", "m203"}},
	}
	// + the two elite spots, the rare patrol (P2-D04) and the region boss m208 last (P2-A11, TestW02RegionBossPool).
	extra := []string{"heishui_el1_elite", "heishui_el2_elite", "heishui_rare", "heishui_region_boss"}
	if len(pools) != len(want)+len(extra) {
		t.Fatalf("w02 pools %+v, want %d and %v", pools, len(want), extra)
	}
	for i, id := range extra {
		if pools[len(want)+i].ID != id {
			t.Fatalf("w02 pool %d is %s, want %s", len(want)+i, pools[len(want)+i].ID, id)
		}
	}
	for i, w := range want {
		p := pools[i]
		if p.ID != w.id || !slices.Equal(p.Monsters, w.monsters) || p.AliveLimit != 12 ||
			p.Window.Lo != 8000 || p.Window.Hi != 12_000 || p.Budget != 1800 ||
			p.ReturnRadius != 20_000 || len(p.Circles) != 18 || !p.OnePerPoint || p.DevOnly {
			t.Fatalf("pool %d %+v", i, p)
		}
	}
}

// Loading w02 with the formal configuration fills every band to 12, only
// with the band's own monsters, each born on one of the band's own points.
func TestW02PoolsFillWithMonstersInTheirBands(t *testing.T) {
	m, pools, tpl, f := w02Spawn(t)
	sp, err := spawn.New(spawn.Config{Pools: pools, Templates: tpl, Space: m, Builder: f,
		Placement: spawn.Placement{Clearance: 1000, SafeMargin: 18_000, Attempts: 32}, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	for at := num.Millis(0); at < 30_000; at += 50 {
		sp.Step(at, ents)
	}
	if sp.Errors() != 0 {
		t.Fatalf("%d placement or build errors", sp.Errors())
	}
	for _, p := range pools {
		if st, _ := sp.Stats(p.ID); st.Alive != p.AliveLimit { // 12 a band, 1 the region boss (P2-A11)
			t.Fatalf("pool %s: %d of %d alive", p.ID, st.Alive, p.AliveLimit)
		}
	}
	seen := map[string]bool{}
	for _, e := range ents.All() {
		var pool *spawn.Pool
		for i := range pools {
			if pools[i].ID == e.Home.Pool {
				pool = &pools[i]
			}
		}
		if pool == nil {
			t.Fatalf("monster %s has no w02 pool (%q)", e.Template, e.Home.Pool)
		}
		if !slices.Contains(pool.Monsters, e.Template) {
			t.Fatalf("pool %s spawned %s, want one of %v", pool.ID, e.Template, pool.Monsters)
		}
		seen[e.Template] = true
		inside := false
		for _, c := range pool.Circles {
			dx, dy := e.Home.Pos.X-c.Center.X, e.Home.Pos.Y-c.Center.Y
			if dx*dx+dy*dy <= c.RadiusMM*c.RadiusMM {
				inside = true
				break
			}
		}
		if !inside {
			t.Fatalf("%s of pool %s born at %v, outside all its points", e.Template, pool.ID, e.Home.Pos)
		}
	}
	for _, id := range []string{"m201", "m202", "m203"} {
		if !seen[id] {
			t.Fatalf("no %s spawned on w02", id)
		}
	}
}

// P2-A11 区域妖王 (03_content/10 §5.1): W02's m208 spawns on one of three r1
// points inside the r14 arena boss_bs (the centre first), one alive, return
// 14 + 35 m (ISS-337⑤), respawn.region_boss 35–60 min, cap.region_boss 2.
func TestW02RegionBossPool(t *testing.T) {
	m, pools, tpl, f := w02Spawn(t)
	i := slices.IndexFunc(pools, func(p spawn.Pool) bool { return p.ID == "heishui_region_boss" })
	if i < 0 {
		t.Fatal("w02 has no heishui_region_boss pool")
	}
	p, centre := pools[i], geom.Pt{X: 184_000, Y: 44_000}
	if !slices.Equal(p.Monsters, []string{"m208"}) || p.AliveLimit != 1 || p.ReturnRadius != 49_000 || p.Budget != 2 ||
		p.Window.Lo != 2_100_000 || p.Window.Hi != 3_600_000 || len(p.Circles) != 3 || p.Circles[0].Center != centre {
		t.Fatalf("pool %+v", p)
	}
	for _, c := range p.Circles {
		if c.RadiusMM != 1000 || !geom.InCircle(centre, 13_000, c.Center) || !m.Standable(c.Center) {
			t.Errorf("point %s %+v: want r1 inside the r14 arena and standable", c.ID, c)
		}
	}
	sp, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: tpl, Space: m, Builder: f,
		Placement: spawn.Placement{Clearance: 1000, SafeMargin: 18_000, Attempts: 32}, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	sp.Step(0, ents)
	if w := sp.BossWindows(nil); len(w) != 1 || !w[0].Alive || w[0].Template != "m208" || sp.Errors() != 0 {
		t.Fatalf("windows %+v errors %d", w, sp.Errors())
	}
}
