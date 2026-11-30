package scene_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

var w01World struct {
	once      sync.Once
	m         *mapdata.Map
	pools     []spawn.Pool
	templates map[string]spawn.Template
	factory   spawn.Factory
	err       error
}

// w01Spawn loads w01 (baked in process), its spawn pools from the formal
// configuration and the monster factory. Templates include drafts: m101–
// m103 are still draft (P1-A13 contract change).
func w01Spawn(tb testing.TB) (*mapdata.Map, []spawn.Pool, map[string]spawn.Template, spawn.Factory) {
	tb.Helper()
	w := &w01World
	w.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			w.err = err
			return
		}
		snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(epoch)}).Load(filepath.Join(data, "config"))
		if err != nil {
			w.err = err
			return
		}
		src, err := os.ReadFile(filepath.Join(data, "maps", "w01", "map.yaml"))
		if err != nil {
			w.err = err
			return
		}
		res, err := mapbake.Bake(src, mapbake.Rules{})
		if err != nil {
			w.err = err
			return
		}
		sc, err := mapdata.SceneOf(snap, "w01")
		if err != nil {
			w.err = err
			return
		}
		if w.m, err = mapdata.Load(res.Bake, mapdata.Options{Scene: sc, Source: src}); err != nil {
			w.err = err
			return
		}
		if w.pools, err = spawn.PoolsFrom(snap, "w01", w.m); err != nil {
			w.err = err
			return
		}
		if w.templates, err = spawn.TemplatesFrom(snap.Rows("monster/monster_templates")); err != nil {
			w.err = err
			return
		}
		b := bind.Bind(snap)
		var mx matrix.Params
		if mx, _, err = bind.Matrix(snap, b.Attr.Params); err != nil {
			w.err = err
			return
		}
		w.factory = spawn.Factory{Matrix: mx, Realm: b.Realm.Params}
	})
	if w.err != nil {
		tb.Fatal(w.err)
	}
	return w.m, w.pools, w.templates, w.factory
}

// The three normal bands of w01 come from spawn_groups: 12 alive, 8–12 s,
// 1800 per hour, 20 m home radius, each on its map circle.
func TestW01SpawnPools(t *testing.T) {
	_, pools, _, _ := w01Spawn(t)
	if len(pools) != 3 {
		t.Fatalf("pools %+v", pools)
	}
	for i, p := range pools {
		want := []string{"qingqiu_a_normal", "qingqiu_b_normal", "qingqiu_c_normal"}[i]
		if p.ID != want || p.AliveLimit != 12 || p.Window.Lo != 8000 || p.Window.Hi != 12_000 || p.Budget != 1800 ||
			p.ReturnRadius != 20_000 || len(p.Circles) != 1 || len(p.Monsters) != 2 {
			t.Fatalf("pool %d %+v", i, p)
		}
	}
}

// A spawned monster carries its template's rank (EntityAppearance.rank)
// and move speed, and the monster model's panel at its node (P1-A08).
func TestMonsterFromTemplate(t *testing.T) {
	_, _, tpl, f := w01Spawn(t)
	m101 := tpl["m101"]
	if m101.Rank != "NORMAL_MELEE" || m101.MoveSpeed != 3000 || m101.Node != 1 {
		t.Fatalf("template %+v", m101)
	}
	e, err := f.Monster(m101, mapdata.Point{X: 78_000, Y: 60_000})
	if err != nil {
		t.Fatal(err)
	}
	an, _ := realm.Anchors(f.Realm, 1)
	model, _ := matrix.MonsterPanel(f.Matrix, "NORMAL_MELEE", an)
	hp, _ := e.Stats.Get(attr.StatHPMax)
	if e.Profile.Rank != "NORMAL_MELEE" || e.Speed() != 3000 || hp != model.HP || e.Combat.HP != model.HP ||
		e.Combat.Interval != model.Interval || e.Attrs.Anchors().K != an.K || !e.Alive || e.Kind != entity.Monster {
		t.Fatalf("monster %+v hp %d, model %+v", e.Profile, hp, model)
	}
	d, err := f.Dummy("dummy", mapdata.Point{X: 1, Y: 1}, 1, 50_000)
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != entity.Dummy || d.Combat.HP != 50_000 || d.Speed() != 0 || d.Attrs.Anchors().K != an.K {
		t.Fatalf("dummy %+v", d)
	}
	if _, err := f.Dummy("dummy", mapdata.Point{}, 1, 0); err == nil {
		t.Fatal("dummy without HP accepted")
	}
}

// runBands runs the three w01 normal bands in a scene for d of fake time,
// killing one monster every second, and checks every tick that no pool
// exceeds its alive limit or its hourly budget and that the table holds
// nothing but living pool monsters.
func runBands(t *testing.T, d num.Millis) {
	m, pools, tpl, f := w01Spawn(t)
	sp, err := spawn.New(spawn.Config{Pools: pools, Templates: tpl, Space: m, Builder: f, Placement: spawn.Placement{Clearance: 1000, SafeMargin: 5000, Attempts: 32}, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	sc, err := scene.New(m, scene.Config{MapID: "w01", Spawner: sp})
	if err != nil {
		t.Fatal(err)
	}
	spawned := map[entity.ID]num.Millis{}
	byHour := map[string]map[num.Millis]int{}
	var seq uint64
	for at := num.Millis(50); at <= d; at += 50 {
		seq++
		tk := zone.Tick{Seq: seq, At: at}
		for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
			sc.Phase(tk, p)
		}
		all := sc.Entities().All()
		for _, e := range all {
			if !e.Alive || e.Kind != entity.Monster {
				t.Fatalf("at %d: entity %d alive %v kind %d left in the table", at, e.ID, e.Alive, e.Kind)
			}
			if _, ok := spawned[e.ID]; !ok {
				spawned[e.ID] = at
				if byHour[e.Home.Pool] == nil {
					byHour[e.Home.Pool] = map[num.Millis]int{}
				}
				byHour[e.Home.Pool][at/3_600_000]++
			}
		}
		total := 0
		for _, p := range pools {
			st, _ := sp.Stats(p.ID)
			if st.Alive > p.AliveLimit || st.Alive+st.Pending != p.AliveLimit || st.UsedThisHour > p.Budget {
				t.Fatalf("at %d: pool %s %+v", at, p.ID, st)
			}
			total += st.Alive
		}
		if total != len(all) {
			t.Fatalf("at %d: %d entities, pools hold %d", at, len(all), total)
		}
		if at%1000 == 0 && len(all) > 0 {
			all[int(at/1000)%len(all)].Alive = false
		}
	}
	for pool, hours := range byHour {
		for h, n := range hours {
			if n > 1800 {
				t.Fatalf("pool %s hour %d: %d spawns", pool, h, n)
			}
		}
	}
	if want := 36 + int(d/1000) - 15; len(spawned) < want {
		t.Fatalf("%d spawns over %d ms with a kill per second, want at least %d", len(spawned), d, want)
	}
	if sp.Errors() != 0 || len(byHour) != 3 {
		t.Fatalf("spawner errors %d, pools seen %d", sp.Errors(), len(byHour))
	}
}

// Three normal bands for two minutes (the hour-long run is the non-race
// step's, spawn_hour_norace_test.go).
func TestW01BandsShort(t *testing.T) { runBands(t, 120_000) }
