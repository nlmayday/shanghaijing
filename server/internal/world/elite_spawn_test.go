package world

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// 总指挥 2026-12-16：青丘妖卫 m104 在精英点 EL-QH-1 (118,72,8) 刷新（03_content/10§3.1 精英点、§5.1
// 每个精英点存活 1、刷新窗 4–8 分钟、回巢 30 m；预算 cap.elite 15/小时）。EL-QH-2 的 m105 本次不开。
func TestQingqiuEliteSpawnsM104AtElQh1(t *testing.T) {
	rt := formalRuntime(t, Options{})
	var p spawn.Pool
	var found bool
	for _, q := range rt.maps["w01"].pools {
		if q.ID == "qingqiu_elite" {
			p, found = q, true
		}
	}
	if !found {
		t.Fatal("w01 has no qingqiu_elite pool")
	}
	if !slices.Equal(p.Monsters, []string{"m104"}) || p.AliveLimit != 1 || p.ReturnRadius != 30_000 || p.Budget != 15 {
		t.Errorf("pool monsters %v alive %d return %d budget %d, want [m104] 1 30000 15", p.Monsters, p.AliveLimit, p.ReturnRadius, p.Budget)
	}
	if p.Window.Lo != 240_000 || p.Window.Hi != 480_000 {
		t.Errorf("respawn window %+v, want 240000–480000 (respawn.elite)", p.Window)
	}
	// §5.1 精英点点位数 3（总指挥选 1）：圆内三个固定点，半径同普通固定点 1 m；彼此 ≥5 m，都在 EL-QH-1 r8 内，
	// 离 w01 每条道路中线 ≥3 m，可站立。一池只活一只，不开 one_per_point。
	center := geom.Pt{X: 118_000, Y: 72_000}
	if len(p.Circles) != 3 || p.OnePerPoint {
		t.Fatalf("pool circles %+v one_per_point %v, want three fixed points without one_per_point", p.Circles, p.OnePerPoint)
	}
	w01 := rt.maps["w01"].in.Map
	for i, c := range p.Circles {
		if c.RadiusMM != 1000 || !geom.InCircle(center, 8000-c.RadiusMM, c.Center) || !w01.Standable(c.Center) {
			t.Errorf("point %s %+v: want r1 inside EL-QH-1 r8 and standable", c.ID, c)
		}
		for _, o := range p.Circles[:i] {
			if geom.Dist2(c.Center, o.Center) < 5000*5000 {
				t.Errorf("points %s and %s closer than 5 m", c.ID, o.ID)
			}
		}
		for id, pts := range w01Routes(t) {
			if d := polylineDist(c.Center, pts); d < 3000 {
				t.Errorf("point %s is %.0f mm from route %s, want ≥3 m", c.ID, d, id)
			}
		}
	}
	s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: rt.tpls, Space: rt.maps["w01"].in.Map,
		Builder: rt.factory, Placement: rt.place, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	s.Step(0, ents)
	elites := aliveOf(ents, "qingqiu_elite")
	if len(elites) != 1 || elites[0].Template != "m104" || !inOnePoint(p, elites[0].Home.Pos) {
		t.Fatalf("after the first step: %d elites %+v, want one m104 on one of the three points", len(elites), elites)
	}
	elites[0].Alive = false
	s.Step(1000, ents)
	for at := num.Millis(1000); at < 240_000; at += 1000 {
		s.Step(at, ents)
		if n := len(aliveOf(ents, "qingqiu_elite")); n != 0 {
			t.Fatalf("respawned at %d ms, before the 4-minute window", at)
		}
	}
	for at := num.Millis(240_000); at <= 482_000; at += 1000 {
		s.Step(at, ents)
	}
	if again := aliveOf(ents, "qingqiu_elite"); len(again) != 1 || again[0].Template != "m104" || !inOnePoint(p, again[0].Home.Pos) {
		t.Errorf("after the 4–8 minute window: %d elites, want one m104 on one of the three points", len(again))
	}
}

func inOnePoint(p spawn.Pool, at geom.Pt) bool {
	for _, c := range p.Circles {
		if geom.InCircle(c.Center, c.RadiusMM, at) {
			return true
		}
	}
	return false
}

// w01Routes reads every route centreline of the w01 source (mm).
func w01Routes(t *testing.T) map[string][]geom.Pt {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "data", "maps", "w01", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]geom.Pt{}
	routes, _ := doc.(map[string]any)["routes"].([]any)
	for _, r := range routes {
		o, _ := r.(map[string]any)
		id, _ := o["id"].(string)
		pts, _ := o["points"].([]any)
		for _, q := range pts {
			xy, _ := q.([]any)
			x, okx := mapsrc.MM(xy[0])
			y, oky := mapsrc.MM(xy[1])
			if !okx || !oky {
				t.Fatalf("route %s: bad point %v", id, q)
			}
			out[id] = append(out[id], geom.Pt{X: x, Y: y})
		}
	}
	if len(out) == 0 {
		t.Fatal("w01 has no routes")
	}
	return out
}

// polylineDist is the distance from p to the polyline (mm).
func polylineDist(p geom.Pt, pts []geom.Pt) float64 {
	best := math.Inf(1)
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		px, py := float64(p.X-a.X), float64(p.Y-a.Y)
		u := 0.0
		if l2 := dx*dx + dy*dy; l2 > 0 {
			u = math.Max(0, math.Min(1, (px*dx+py*dy)/l2))
		}
		best = math.Min(best, math.Hypot(px-u*dx, py-u*dy))
	}
	return best
}

func aliveOf(ents *entity.Table, pool string) []*entity.Entity {
	var out []*entity.Entity
	for _, e := range ents.All() {
		if e.Kind == entity.Monster && e.Alive && e.Home.Pool == pool {
			out = append(out, e)
		}
	}
	return out
}
