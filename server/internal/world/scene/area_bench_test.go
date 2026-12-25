package scene_test

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// areaCrowd is the area rig with n monsters inside a 3 m damage area whose
// cap is n (every one is hit each tick).
func areaCrowd(b *testing.B, n int) (*castRig, []*entity.Entity) {
	b.Helper()
	r, _ := areaRig(b, map[string]map[string]any{"qmj_q2": {"max_targets": int64(n)}}, nil)
	o := geom.Pt{X: start + 20_000, Y: start}
	ms := make([]*entity.Entity, n)
	for i := range n {
		m, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Monster, Template: "M101", Alive: true})
		if err != nil {
			b.Fatal(err)
		}
		m.Move.Place(geom.Pt{X: o.X + int64(i%16)*150 - 1200, Y: o.Y + int64(i/16)*150 - 600})
		setStat(m, attr.StatHPMax, 1<<40)
		m.Combat.HP = 1 << 40
		m.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
		ms[i] = m
	}
	r.spawn(b, r.pl, scene.AreaSpec{Effect: "t_field", Skill: "qmj_q2", Shape: circle(o, 3000)})
	return r, ms
}

// One damage tick of an area with N targets: selection plus N settlements
// through the damage pipeline and their publication (DamageDealt,
// combat.damage.applied).
func BenchmarkAreaTick(b *testing.B) {
	for _, n := range []int{8, 32, 128} {
		b.Run(fmt.Sprint("targets=", n), func(b *testing.B) {
			r, _ := areaCrowd(b, n)
			tk := zone.Tick{Seq: r.n, At: r.at()}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if got := r.sc.AreaTickForBench(tk); got != n {
					b.Fatalf("%d targets, want %d", got, n)
				}
				r.ev.list = r.ev.list[:0]
				r.fr.list, r.fr.conns = r.fr.list[:0], r.fr.conns[:0]
			}
		})
	}
}

// The target choice of one area tick alone (no allocation once the
// buffers have grown).
func BenchmarkAreaTargets(b *testing.B) {
	for _, n := range []int{8, 32, 128} {
		b.Run(fmt.Sprint("targets=", n), func(b *testing.B) {
			r, _ := areaCrowd(b, n)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if got := r.sc.AreaTargetsForBench(); got != n {
					b.Fatalf("%d targets, want %d", got, n)
				}
			}
		})
	}
}
