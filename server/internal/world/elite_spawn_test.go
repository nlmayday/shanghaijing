package world

import (
	"slices"
	"testing"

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
	center := geom.Pt{X: 118_000, Y: 72_000}
	if len(p.Circles) != 1 || p.Circles[0].ID != "sc_el_qh_1" || p.Circles[0].Center != center || p.Circles[0].RadiusMM != 8000 {
		t.Fatalf("pool circles %+v, want sc_el_qh_1 at (118,72) r8", p.Circles)
	}
	s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: rt.tpls, Space: rt.maps["w01"].in.Map,
		Builder: rt.factory, Placement: rt.place, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	s.Step(0, ents)
	elites := aliveOf(ents, "qingqiu_elite")
	if len(elites) != 1 || elites[0].Template != "m104" || !geom.InCircle(center, 8000, elites[0].Home.Pos) {
		t.Fatalf("after the first step: %d elites %+v, want one m104 in EL-QH-1", len(elites), elites)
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
	if again := aliveOf(ents, "qingqiu_elite"); len(again) != 1 || again[0].Template != "m104" {
		t.Errorf("after the 4–8 minute window: %d elites, want one m104", len(again))
	}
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
