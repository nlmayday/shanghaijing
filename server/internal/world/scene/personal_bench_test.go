package scene_test

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/personal"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// stubMonsters builds a plain monster of the template (the bench needs no
// stats).
type stubMonsters struct{}

func (stubMonsters) Monster(t spawn.Template, at geom.Pt) (entity.Entity, error) {
	return entity.Entity{Kind: entity.Monster, Template: t.ID, Alive: true, Move: move.NewMover(at, 0, 0)}, nil
}

// The personal unit phase each tick (P2-A20) with n players watching the
// unit's objective, the rig's player in the circle with its unit, the
// others outside: no allocation once the unit is in play.
func BenchmarkPersonalStep(b *testing.B) {
	for _, n := range []int{16, 128} {
		b.Run(fmt.Sprint("players=", n), func(b *testing.B) {
			center := geom.Pt{X: start, Y: start}
			units := []scene.PersonalUnit{{Def: personal.Def{ID: "pu_bench", Monster: "m_pers", TriggerRadius: 5_000,
				LeaveRadius: 12_000, Kind: personal.KindKill, Ref: "m_pers"}, Center: center, Template: spawn.Template{ID: "m_pers"}}}
			r := newCastRigOn(b, flat{}, cast.Config{}, scene.Config{PersonalUnits: units, Monsters: stubMonsters{},
				Quests: &scene.QuestConfig{}})
			log := port.QuestLog{Version: 1, Watches: []port.QuestWatch{{Kind: port.QuestKill, Ref: "m_pers"}}}
			tk := zone.Tick{Seq: r.n, At: r.at()}
			for i := range n {
				c := port.CharacterID(100 + i)
				if _, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: c, Alive: true,
					Move: move.NewMover(geom.Pt{X: start + 30_000 + int64(i)*100, Y: start}, 0, 0)}); err != nil {
					b.Fatal(err)
				}
				r.sc.QuestsLoaded(tk, c, log, nil)
			}
			r.sc.QuestsLoaded(tk, 9, log, nil)
			if got := r.sc.PersonalStepForBench(tk); got != 1 {
				b.Fatalf("%d units in play, want 1", got)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if got := r.sc.PersonalStepForBench(tk); got != 1 {
					b.Fatalf("%d units in play", got)
				}
			}
		})
	}
}
