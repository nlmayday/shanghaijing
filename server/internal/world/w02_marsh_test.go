package world

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 黑水泽深泽区 DZ-BS-1（03_content/10§3.2，地图 slow_zones dz_bs_1 → world/hazard_zones hz_bs_deep_marsh）：
// 玩家站进去减速，怪物不减速（ISS-224①，总指挥 2026-12-17 裁定只对玩家）。减速量只来自配置的效果行。
func TestW02DeepMarshSlowsPlayersNotMonsters(t *testing.T) {
	const zoneEffect = "eff_deep_marsh_slow"
	inMarsh := geom.Pt{X: 95_000, Y: 152_000} // dz_bs_1 内
	_, maps := regionRuntime(t)
	if sz, ok := maps["w02"].SlowZoneAt(inMarsh); !ok || sz.ID != "dz_bs_1" || sz.HazardID != "hz_bs_deep_marsh" {
		t.Fatalf("w02 slow zone at %v: %+v %v, want dz_bs_1 / hz_bs_deep_marsh", inMarsh, sz, ok)
	}
	spawn, _ := maps["w02"].SpawnPoint("spawn_bs")
	r := regionHarness(t, "w02", spawn.Center)
	r.settle(2)
	base, _ := r.playerOn("w02", 9)
	r.placeAt("w02", 9, inMarsh)
	r.settle(2)
	e, _ := r.playerOn("w02", 9)
	if e.Hazard != "hz_bs_deep_marsh" || !holdsEffect(e, zoneEffect) || e.Speed() >= base.Speed() {
		t.Fatalf("player in dz_bs_1: hazard %q speed %d (base %d) effects %+v", e.Hazard, e.Speed(), base.Speed(), e.Combat.Effects)
	}

	var mob entity.ID
	r.onMap("w02", func(_ zone.Tick, sc *scene.Scene) {
		for _, x := range sc.Entities().All() {
			if x.Kind == entity.Monster && x.Alive {
				mob = x.ID
				sc.Place(x, inMarsh)
				return
			}
		}
	})
	if mob == 0 {
		t.Fatal("no monster on w02")
	}
	r.settle(1)
	r.onMap("w02", func(_ zone.Tick, sc *scene.Scene) {
		m, ok := sc.Entities().Get(mob)
		if !ok {
			t.Fatal("monster gone")
		}
		if _, in := maps["w02"].SlowZoneAt(m.Move.Pos()); !in {
			t.Fatalf("monster left the marsh at %v", m.Move.Pos())
		}
		if m.Hazard != "" || holdsEffect(*m, zoneEffect) {
			t.Errorf("monster in dz_bs_1 slowed: hazard %q effects %+v", m.Hazard, m.Combat.Effects)
		}
	})
}

func holdsEffect(e entity.Entity, effect string) bool {
	for _, x := range append(append([]entity.Effect(nil), e.Combat.Effects...), e.Combat.Held...) {
		if x.Effect == effect {
			return true
		}
	}
	return false
}
