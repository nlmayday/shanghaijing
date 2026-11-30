package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// walkingScene has n entities walking in different directions.
func walkingScene(tb testing.TB, n int) *scene.Scene {
	tb.Helper()
	sc := newScene(tb, flat{}, scene.Config{})
	i, _ := attr.StatMoveSpeed.Index()
	for k := 0; k < n; k++ {
		e := entity.Entity{Kind: entity.Monster, Alive: true,
			Move: move.NewMover(geom.Pt{X: 250_000, Y: 250_000}, 0, 0)}
		e.Stats.Values[i] = 5000
		p, err := sc.Entities().Add(e)
		if err != nil {
			tb.Fatal(err)
		}
		p.Move.Direction(1, uint32(k*7_919)%move.MaxFacing, move.Free)
	}
	return sc
}

// BenchmarkSceneMovement200 is the movement phase of one tick with 200
// walking entities (no P1-A03 threshold; recorded for the P1-D13 baseline).
func BenchmarkSceneMovement200(b *testing.B) {
	sc := walkingScene(b, 200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// 1 ms per tick keeps everyone inside the map for any b.N.
		sc.Phase(zone.Tick{Seq: uint64(i + 1), At: num.Millis(i + 1)}, zone.PhaseMovement)
	}
}

// The movement phase allocates nothing (AGENTS.md §5 hot path).
func TestMovementPhaseAllocs(t *testing.T) {
	sc := walkingScene(t, 50)
	seq := uint64(0)
	allocs := testing.AllocsPerRun(100, func() {
		seq++
		sc.Phase(zone.Tick{Seq: seq, At: num.Millis(seq * 50)}, zone.PhaseMovement)
	})
	if allocs != 0 {
		t.Fatalf("movement phase: %.1f allocs", allocs)
	}
}
