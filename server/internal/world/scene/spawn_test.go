package scene_test

import (
	"errors"
	"maps"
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
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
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
	snap      *gamedata.Snapshot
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
		w.snap = snap
		if w.pools, err = spawn.PoolsFrom(snap, "w01", w.m, "production"); err != nil {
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
// 1800 per hour, 20 m home radius, each on its map circle. The fourth pool
// is the M104 elite spot EL-QH-1 (controller 2026-12-16), the fifth the
// M106 rare patrolling route rare_qh_m106 (P2-A10), the sixth the tutorial
// fox point (ISS-330, TestW01TutorialFoxPool), the seventh the region boss
// m108 (P2-A11, world TestRegionBossPools).
func TestW01SpawnPools(t *testing.T) {
	_, pools, _, _ := w01Spawn(t)
	if len(pools) != 8 {
		t.Fatalf("pools %+v", pools)
	}
	if r := pools[4]; r.ID != "qingqiu_rare" || r.AliveLimit != 1 || len(r.Route) == 0 || len(r.Monsters) != 1 || r.Monsters[0] != "m106" {
		t.Fatalf("rare pool %+v", r)
	}
	if el := pools[3]; el.ID != "qingqiu_elite" || el.AliveLimit != 1 || len(el.Circles) != 3 || len(el.Monsters) != 1 || el.Monsters[0] != "m104" {
		t.Fatalf("elite pool %+v", el)
	}
	for i, p := range pools[:3] {
		want := []string{"qingqiu_a_normal", "qingqiu_b_normal", "qingqiu_c_normal"}[i]
		if p.ID != want || p.AliveLimit != 12 || p.Window.Lo != 8000 || p.Window.Hi != 12_000 || p.Budget != 1800 ||
			p.ReturnRadius != 20_000 || len(p.Circles) != 18 || len(p.Monsters) != 2 {
			t.Fatalf("pool %d %+v", i, p)
		}
		// ISS-305④ density plan 1: 18 fixed 1 m points, one living monster
		// per point; the plan 2 min spacing is gone from the bands.
		if !p.OnePerPoint || p.MinSpacing != 0 || p.DevOnly {
			t.Fatalf("pool %s one per point %v min spacing %d dev only %v, want one per point, no spacing, formal",
				p.ID, p.OnePerPoint, p.MinSpacing, p.DevOnly)
		}
		for _, c := range p.Circles {
			if c.RadiusMM != 1000 {
				t.Fatalf("pool %s point %s radius %d, want 1000", p.ID, c.ID, c.RadiusMM)
			}
		}
	}
}

// ISS-304: with the formal 18 m safe-zone margin the three bands fill to
// 12 each on their 18 fixed points (ISS-305④ plan 1), and in dev the
// training spot (dev_only, moved 18 m out of the camp margin) still gets
// its monsters and dummies.
func TestW01PoolsFillWithFormalMargin(t *testing.T) {
	m, _, tpl, f := w01Spawn(t)
	pools, err := spawn.PoolsFrom(w01World.snap, "w01", m, "dev")
	if err != nil {
		t.Fatal(err)
	}
	devTpl, err := spawn.TemplatesFrom(spawn.RowsInScope(w01World.snap.ActiveRows("monster/monster_templates"), "dev"))
	if err != nil {
		t.Fatal(err)
	}
	for id, v := range tpl {
		devTpl[id] = v
	}
	f.DummyNode = 1
	if p := poolByID(t, pools, "qingqiu_train_dev"); !p.DevOnly {
		t.Fatalf("training pool not marked dev_only: %+v", p)
	}
	sp, err := spawn.New(spawn.Config{Pools: pools, Templates: devTpl, Space: m, Builder: f,
		Placement: spawn.Placement{Clearance: 1000, SafeMargin: 18_000, Attempts: 32}, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	for at := num.Millis(0); at < 30_000; at += 50 {
		sp.Step(at, ents)
	}
	if sp.Errors() != 0 {
		t.Fatalf("%d placement or build errors (training dummies refused?)", sp.Errors())
	}
	for _, p := range pools {
		if st, _ := sp.Stats(p.ID); st.Alive != p.AliveLimit {
			t.Fatalf("pool %s: %d of %d alive", p.ID, st.Alive, p.AliveLimit)
		}
	}
}

// The dev training spot (user play-test request): in dev and test only, a
// pool of 3 m101 and 2 training dummies on a map circle at least 18 m
// outside the camp's safe zone (ISS-304); staging and production do not
// load it.
func TestW01DevTrainingPool(t *testing.T) {
	m, formal, _, _ := w01Spawn(t)
	snap := w01World.snap
	for _, env := range []string{"staging", "production"} {
		pools, err := spawn.PoolsFrom(snap, "w01", m, env)
		if err != nil || len(pools) != len(formal) {
			t.Fatalf("%s: %d pools (%v), want the %d formal ones", env, len(pools), err, len(formal))
		}
	}
	for _, env := range []string{"dev", "test"} {
		pools, err := spawn.PoolsFrom(snap, "w01", m, env)
		if err != nil || len(pools) != len(formal)+2 {
			t.Fatalf("%s: %d pools (%v)", env, len(pools), err)
		}
		p := poolByID(t, pools, "qingqiu_train_dev")
		if len(p.Monsters) != 1 || p.Monsters[0] != "m101" || p.AliveLimit != 3 ||
			p.Dummies != 2 || p.DummyHP <= 0 || len(p.Circles) != 1 {
			t.Fatalf("%s: training pool %+v", env, p)
		}
		// ISS-304: the whole circle keeps the formal 18 m from the safe zone.
		if c := p.Circles[0]; m.NearSafeZone(c.Center, 18_000+c.RadiusMM) {
			t.Fatalf("training circle %v (radius %d) is within 18 m of the safe zone", c.Center, c.RadiusMM)
		}
	}
}

func poolByID(t *testing.T, pools []spawn.Pool, id string) spawn.Pool {
	t.Helper()
	for _, p := range pools {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no pool %s among %d", id, len(pools))
	return spawn.Pool{}
}

// The dev high-damage monster (P1-C14 e2e, "stand still and die within
// 30 s") has its own dev_only pool: one m_dev_brute on a circle farther
// from the camp than the training spot and away from the training spot and
// the normal bands (its 8 m aggro must not reach the play-testers or the
// formal monsters). Dev and test load it; staging and
// production load neither the pool nor the template.
func TestW01DevBrutePool(t *testing.T) {
	m, formal, _, _ := w01Spawn(t)
	snap := w01World.snap
	rows := snap.ActiveRows("monster/monster_templates")
	for _, env := range []string{"staging", "production"} {
		pools, err := spawn.PoolsFrom(snap, "w01", m, env)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pools {
			if p.ID == "qingqiu_brute_dev" {
				t.Fatalf("%s loads the dev brute pool", env)
			}
		}
		tpls, err := spawn.TemplatesFrom(spawn.RowsInScope(rows, env))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := tpls["m_dev_brute"]; ok {
			t.Fatalf("%s loads the m_dev_brute template", env)
		}
		if _, ok := tpls["m101"]; !ok {
			t.Fatalf("%s lost m101", env)
		}
	}
	for _, env := range []string{"dev", "test"} {
		pools, err := spawn.PoolsFrom(snap, "w01", m, env)
		if err != nil || len(pools) != len(formal)+2 {
			t.Fatalf("%s: %d pools (%v)", env, len(pools), err)
		}
		p := poolByID(t, pools, "qingqiu_brute_dev")
		if len(p.Monsters) != 1 || p.Monsters[0] != "m_dev_brute" || p.AliveLimit != 1 || p.Dummies != 0 || len(p.Circles) != 1 {
			t.Fatalf("%s: brute pool %+v", env, p)
		}
		tpls, err := spawn.TemplatesFrom(spawn.RowsInScope(rows, env))
		if err != nil || !slices.Equal(tpls["m_dev_brute"].Skills, []build.SkillID{"dev_brute_bite"}) {
			t.Fatalf("%s: template %+v (%v)", env, tpls["m_dev_brute"], err)
		}
		far := p.Circles[0]
		// An idle brute standing anywhere in its circle notices players
		// within its aggro radius, so a circle is safe when it is farther
		// than aggro plus both radii from every other circle.
		reach := int64(tpls["m_dev_brute"].Aggro)
		train := poolByID(t, pools, "qingqiu_train_dev")
		others := append([]spawn.Pool{train}, formal...)
		for _, other := range others {
			for _, c := range other.Circles {
				dx, dy := far.Center.X-c.Center.X, far.Center.Y-c.Center.Y
				if lim := reach + int64(far.RadiusMM) + int64(c.RadiusMM); dx*dx+dy*dy <= lim*lim {
					t.Fatalf("%s: brute circle %v is within reach (%d mm) of circle %v", env, far.Center, lim, c.Center)
				}
			}
		}
		if m.NearSafeZone(far.Center, 20_000) {
			t.Fatalf("%s: brute circle %v should be more than 20 m outside the safe zone", env, far.Center)
		}
	}
}

// leakySource widens the training row's environment_scope to every
// environment (a misconfiguration CFG-CHK-025 also reports).
type leakySource struct{ bind.Source }

func (l leakySource) ActiveRows(table string) []map[string]any {
	rows := l.Source.ActiveRows(table)
	if table != "world/spawn_groups" {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if r["id"] == "qingqiu_train_dev" || r["id"] == "qingqiu_brute_dev" {
			r = maps.Clone(r)
			r["environment_scope"] = []any{"dev", "test", "staging", "production"}
		}
		out = append(out, r)
	}
	return out
}

// A dev_only pool that would load in staging or production refuses the
// assembly (the server does not start), like real-name passthrough.
func TestDevOnlyPoolRefusedInFormalEnvironments(t *testing.T) {
	m, _, _, _ := w01Spawn(t)
	src := leakySource{w01World.snap}
	for _, env := range []string{"staging", "production"} {
		if _, err := spawn.PoolsFrom(src, "w01", m, env); !errors.Is(err, spawn.ErrConfig) {
			t.Fatalf("%s with a dev_only pool in scope: %v", env, err)
		}
	}
	if pools, err := spawn.PoolsFrom(src, "w01", m, "dev"); err != nil || len(pools) != 10 { // + the region boss (P2-A11), + EL-QH-2 (P2-D04)
		t.Fatalf("dev: %d pools %v", len(pools), err)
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
	// Codex art resource ID (monster_templates.art_id → EntityAppearance.art_id).
	if m101.ArtID != "MON_M101_DEFAULT_ART_V001" || e.Profile.ArtID != m101.ArtID {
		t.Fatalf("art id: template %q, profile %q", m101.ArtID, e.Profile.ArtID)
	}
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
	// three bands, the elite spot, the rare (P2-A10), the tutorial foxes (ISS-330) and the region boss (P2-A11)
	if sp.Errors() != 0 || len(byHour) != 8 {
		t.Fatalf("spawner errors %d, pools seen %d", sp.Errors(), len(byHour))
	}
}

// Three normal bands for two minutes (the hour-long run is the non-race
// step's, spawn_hour_norace_test.go).
func TestW01BandsShort(t *testing.T) { runBands(t, 120_000) }

// ISS-330 (controller 2026-12-25): the tutorial fox pool loads in every
// environment and, although its circle is only a few metres outside the
// camp, fills to its limit under the formal 18 m placement margin (it
// keeps its own tutorial margin); a dead fox is replaced exactly
// QUEST-TUTORIAL-V1/target_respawn_ms (5 s) later, on its circle.
func TestW01TutorialFoxPool(t *testing.T) {
	m, pools, tpl, f := w01Spawn(t)
	p := poolByID(t, pools, "qingqiu_tutorial")
	if len(p.Monsters) != 1 || p.Monsters[0] != "m101_tut" || len(p.Circles) != 1 || p.AliveLimit < 3 || p.AliveLimit > 4 {
		t.Fatalf("tutorial pool %+v", p)
	}
	if p.Window.Lo != 5000 || p.Window.Hi != 5000 || p.SafeMargin <= 0 || p.SafeMargin >= 18_000 {
		t.Fatalf("tutorial pool window %+v safe margin %d, want 5 s and a margin under the formal 18 m", p.Window, p.SafeMargin)
	}
	if !m.NearSafeZone(p.Circles[0].Center, 18_000) {
		t.Fatalf("tutorial circle %v is not near the camp; the test would not exercise the margin", p.Circles[0].Center)
	}
	sp, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: tpl, Space: m, Builder: f,
		Placement: spawn.Placement{Clearance: 1000, SafeMargin: 18_000, Attempts: 32}, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	sp.Step(0, ents)
	if st, _ := sp.Stats(p.ID); st.Alive != p.AliveLimit {
		t.Fatalf("%d of %d tutorial foxes after the first step", st.Alive, p.AliveLimit)
	}
	var victim *entity.Entity
	c := p.Circles[0]
	for _, e := range ents.All() {
		if e.Template != "m101_tut" {
			t.Fatalf("pool spawned %s", e.Template)
		}
		dx, dy := e.Move.Pos().X-c.Center.X, e.Move.Pos().Y-c.Center.Y
		if dx*dx+dy*dy > c.RadiusMM*c.RadiusMM {
			t.Fatalf("fox at %v outside its circle %+v", e.Move.Pos(), c)
		}
		victim = e
	}
	const died num.Millis = 1000
	victim.Alive = false
	sp.Step(died, ents)
	if st, _ := sp.Stats(p.ID); st.Alive != p.AliveLimit-1 || st.NextDue != died+5000 {
		t.Fatalf("after a death: %+v, want %d alive and the replacement due at %d", st, p.AliveLimit-1, died+5000)
	}
	sp.Step(died+4950, ents)
	if st, _ := sp.Stats(p.ID); st.Alive != p.AliveLimit-1 {
		t.Fatalf("replacement came early: %+v", st)
	}
	sp.Step(died+5000, ents)
	if st, _ := sp.Stats(p.ID); st.Alive != p.AliveLimit {
		t.Fatalf("no replacement 5 s after the death: %+v", st)
	}
}
