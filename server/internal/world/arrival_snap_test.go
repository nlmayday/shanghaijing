package world

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// 落点吸附，用仓库的正式山海城（town01）与 WORLD-RUNTIME-V1 的 body_radius_m：存档在阻挡 blk_sh_2
// 里、或在它上沿外 1.6 mm（开发机 p1-jia 2026-12-17 的存档点），登录后站在离所有阻挡边至少一个身体
// 半径的点上，且离存档点不远；本来就站得开的存档点原样保留。

// clearOf reports whether p is standable on m and at least r from every
// blocker edge (independent of the snap code).
func clearOf(m *mapdata.Map, p geom.Pt, r int64) bool {
	if !m.Standable(p) {
		return false
	}
	for _, w := range m.WallsNear(geom.Pt{X: p.X - r, Y: p.Y - r}, geom.Pt{X: p.X + r, Y: p.Y + r}, nil) {
		if !geom.SegDistAtLeast(p, w.A, w.B, r) {
			return false
		}
	}
	return true
}

func TestTown01SavedPositionsSnapClear(t *testing.T) {
	rt, maps := regionRuntime(t)
	town := maps["town01"]
	radius := int64(rt.rt.BodyRadius)
	if radius <= 0 {
		t.Fatalf("body radius %d", radius)
	}
	cases := []struct {
		name  string
		saved geom.Pt
		reach int64 // the landing is at most this far from the save; 0: unchanged
	}{
		{"inside blk_sh_2", geom.Pt{X: 100_000, Y: 26_000}, 10_000},
		{"1.6 mm above blk_sh_2", geom.Pt{X: 102_002, Y: 28_802}, 1_000},
		{"standable", geom.Pt{X: 102_002, Y: 33_000}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.reach == 0 && !clearOf(town, c.saved, radius) {
				t.Fatalf("fixture %v is not clear", c.saved)
			}
			if c.reach != 0 && clearOf(town, c.saved, radius) {
				t.Fatalf("fixture %v is already clear", c.saved)
			}
			r := regionHarness(t, "town01", c.saved)
			e, ok := r.playerOn("town01", 9)
			if !ok {
				t.Fatal("not on town01")
			}
			got := e.Move.Pos()
			switch {
			case c.reach == 0 && got != c.saved:
				t.Errorf("clear save %v moved to %v", c.saved, got)
			case c.reach != 0 && (!clearOf(town, got, radius) || geom.Dist2(got, c.saved) > c.reach*c.reach):
				t.Errorf("save %v landed at %v (clear %v, %d mm² away), want a clear point within %d mm",
					c.saved, got, clearOf(town, got, radius), geom.Dist2(got, c.saved), c.reach)
			}
		})
	}
}
