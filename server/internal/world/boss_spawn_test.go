package world

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// P2-A11 区域妖王 (03_content/10 §5.1 区域妖王行: alive 1, three points
// including the arena centre, return 35 m off the arena; respawn.region_boss
// 35–60 min, cap.region_boss): W01's m108 and W02's m208 spawn on one of
// three r1 points inside their boss arena (r14, 09 §3.3 clearance 12 m),
// one alive, return radius 14 + 35 m (ISS-337⑤), and publishes a window.
// W02's m208: scene/w02_spawn_test.go TestW02RegionBossPool.
func TestRegionBossPools(t *testing.T) {
	rt := formalRuntime(t, Options{})
	for _, c := range []struct {
		pool, monster string
		mapID         port.MapID
		centre        geom.Pt
	}{
		{"qingqiu_region_boss", "m108", "w01", geom.Pt{X: 184_000, Y: 170_000}},
	} {
		var p spawn.Pool
		i := slices.IndexFunc(rt.maps[c.mapID].pools, func(q spawn.Pool) bool { return q.ID == c.pool })
		if i < 0 {
			t.Fatalf("%s has no %s pool", c.mapID, c.pool)
		}
		p = rt.maps[c.mapID].pools[i]
		if !slices.Equal(p.Monsters, []string{c.monster}) || p.AliveLimit != 1 || p.ReturnRadius != 49_000 || p.Budget != 2 ||
			p.Window.Lo != 2_100_000 || p.Window.Hi != 3_600_000 {
			t.Errorf("%s: monsters %v alive %d return %d budget %d window %+v", c.pool, p.Monsters, p.AliveLimit, p.ReturnRadius, p.Budget, p.Window)
		}
		m := rt.maps[c.mapID].in.Map
		if len(p.Circles) != 3 || p.Circles[0].Center != c.centre {
			t.Fatalf("%s: points %+v, want three with the arena centre first", c.pool, p.Circles)
		}
		for _, pt := range p.Circles {
			if pt.RadiusMM != 1000 || !geom.InCircle(c.centre, 14_000-pt.RadiusMM, pt.Center) || !m.Standable(pt.Center) {
				t.Errorf("%s point %s %+v: want r1 inside the r14 arena and standable", c.pool, pt.ID, pt)
			}
		}
		s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: rt.tpls, Space: m, Builder: rt.factory, Placement: rt.place, Seed: 5})
		if err != nil {
			t.Fatal(err)
		}
		ents := entity.NewTable()
		s.Step(0, ents)
		bosses := aliveOf(ents, c.pool)
		if len(bosses) != 1 || bosses[0].Template != c.monster || bosses[0].Profile.Rank != "REGION_BOSS" || !inOnePoint(p, bosses[0].Home.Pos) {
			t.Fatalf("%s after the first step: %+v", c.pool, bosses)
		}
		if w := s.BossWindows(nil); len(w) != 1 || !w[0].Alive || w[0].Template != c.monster {
			t.Fatalf("%s windows %+v", c.pool, w)
		}
	}
}
