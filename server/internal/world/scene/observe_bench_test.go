package scene_test

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The channel timeline step each tick (P2-A21) with n other players on the
// map and the rig's player holding an observation on the dummy: the hold's
// break checks allocate nothing.
func BenchmarkObserveChannels(b *testing.B) {
	for _, n := range []int{16, 128} {
		b.Run(fmt.Sprint("players=", n), func(b *testing.B) {
			o := newObsRig(b)
			for i := range n {
				if _, err := o.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(100 + i),
					Alive: true, Move: move.NewMover(geom.Pt{X: start + 30_000 + int64(i)*100, Y: start}, 0, 0)}); err != nil {
					b.Fatal(err)
				}
			}
			o.tick(observeReq("ob1", uint64(o.dummy.ID)))
			tk := zone.Tick{Seq: o.n, At: o.at()}
			if !o.sc.ChannelsForBench(tk, o.pl) {
				b.Fatal("no hold in progress")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if !o.sc.ChannelsForBench(tk, o.pl) {
					b.Fatal("hold ended")
				}
			}
		})
	}
}
