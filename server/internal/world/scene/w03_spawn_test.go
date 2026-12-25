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
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

var w03World struct {
	once      sync.Once
	m         *mapdata.Map
	pools     []spawn.Pool
	templates map[string]spawn.Template
	factory   spawn.Factory
	err       error
}

// w03Spawn loads w03 (baked in process) with its spawn pools from the formal
// configuration (production scope) and the monster factory.
func w03Spawn(tb testing.TB) (*mapdata.Map, []spawn.Pool, map[string]spawn.Template, spawn.Factory) {
	tb.Helper()
	w := &w03World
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
			src, err := os.ReadFile(filepath.Join(data, "maps", "w03", "map.yaml"))
			if err != nil {
				return err
			}
			res, err := mapbake.Bake(src, mapbake.Rules{})
			if err != nil {
				return err
			}
			sc, err := mapdata.SceneOf(snap, "w03")
			if err != nil {
				return err
			}
			if w.m, err = mapdata.Load(res.Bake, mapdata.Options{Scene: sc, Source: src}); err != nil {
				return err
			}
			if w.pools, err = spawn.PoolsFrom(snap, "w03", w.m, "production"); err != nil {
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

// The three normal bands of w03 赤炎山 (white-box SP-CY-A/B/C: M301/M302,
// M302/M303, M301/M303; 总指挥 2026-12-25) come from spawn_groups like w02's: 18 fixed 1 m points, one per
// point, 12 alive, 8–12 s, 1800 per hour, 20 m home radius.
func TestW03SpawnPools(t *testing.T) {
	_, pools, _, _ := w03Spawn(t)
	want := []struct {
		id       string
		monsters []string
	}{
		{"chiyan_a_normal", []string{"m301", "m302"}},
		{"chiyan_b_normal", []string{"m302", "m303"}},
		{"chiyan_c_normal", []string{"m301", "m303"}},
	}
	if len(pools) != len(want) {
		t.Fatalf("w03 pools %+v, want %d", pools, len(want))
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

// Loading w03 with the formal configuration fills every band to 12, only
// with the band's own monsters, each born on one of the band's own points.
func TestW03PoolsFillWithMonstersInTheirBands(t *testing.T) {
	m, pools, tpl, f := w03Spawn(t)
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
		if st, _ := sp.Stats(p.ID); st.Alive != 12 {
			t.Fatalf("pool %s: %d of 12 alive", p.ID, st.Alive)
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
			t.Fatalf("monster %s has no w03 pool (%q)", e.Template, e.Home.Pool)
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
	for _, id := range []string{"m301", "m302", "m303"} {
		if !seen[id] {
			t.Fatalf("no %s spawned on w03", id)
		}
	}
}
