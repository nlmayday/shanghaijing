package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// areaViewCrowd is the area rig with n long heal areas spread around the two
// players, all shown already.
func areaViewCrowd(tb testing.TB, n int) *castRig {
	tb.Helper()
	r, _ := areaRig(tb, nil, nil)
	for i := range n {
		at := geom.Pt{X: start + int64(i%10)*1000, Y: start + int64(i/10)*1000}
		if _, err := r.sc.SpawnArea(r.next(), r.peer, scene.AreaSpec{Effect: "t_heal_field", Skill: "bcd_h1", Shape: circle(at, 1000)}); err != nil {
			tb.Fatal(err)
		}
	}
	r.tick()
	r.fr.take()
	return r
}

// AGENTS.md §5 (hot path): a steady tick of the ground area views — nothing
// spawned, ended or moved out of sight — allocates nothing.
func TestAreaSyncSteadyNoAlloc(t *testing.T) {
	r := areaViewCrowd(t, 20)
	tk := r.next()
	r.sc.AreaSyncForTest(tk)
	if n := testing.AllocsPerRun(100, func() { r.sc.AreaSyncForTest(tk) }); n != 0 {
		t.Fatalf("steady area sync allocates %v per run", n)
	}
}

// BenchmarkAreaSync20 is the ground area view sync with 20 areas in view
// of two players.
func BenchmarkAreaSync20(b *testing.B) {
	r := areaViewCrowd(b, 20)
	tk := r.next()
	r.sc.AreaSyncForTest(tk)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.sc.AreaSyncForTest(tk)
	}
}
