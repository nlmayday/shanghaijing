package ai_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// BenchmarkChase60 is the AI phase with 60 monsters chasing 60 players
// that keep 6 m ahead of them (P1-A14 completion: under 2 ms a tick, an
// engineering initial value).
func BenchmarkChase60(b *testing.B) {
	br, err := ai.New(testRules, flat{}, nil)
	if err != nil {
		b.Fatal(err)
	}
	h := host{ents: entity.NewTable()}
	type pair struct{ pl, mob *entity.Entity }
	var pairs []pair
	for i := range int64(60) {
		at := geom.Pt{X: i * 100_000, Y: 0}
		pl, _ := h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1 + i), Alive: true, Move: move.NewMover(geom.Pt{X: at.X + 6000}, 0, 0)})
		m, _ := h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true, Home: entity.Home{Pos: at, ReturnRadius: 1 << 30},
			Mob: entity.Mob{Aggro: 8000, Leash: 1 << 30, Skills: []build.SkillID{"n01_bite"}}, Move: move.NewMover(at, 0, 0)})
		i, _ := attr.StatMoveSpeed.Index()
		m.Stats.Values[i] = 3000
		pairs = append(pairs, pair{pl, m})
	}
	now := num.Millis(0)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		now += 50
		b.StopTimer()
		for _, p := range pairs {
			p.mob.Move.Step(now, p.mob.Speed(), flat{}, p.mob.Lock())
			mp := p.mob.Move.Pos()
			p.pl.Move.Place(geom.Pt{X: mp.X + 6000, Y: mp.Y})
		}
		b.StartTimer()
		br.Step(h, now)
	}
}

// BenchmarkRotation60 is the AI phase with 60 elites in reach of their
// targets choosing skills (ISS-316). signature: a rank attack and a
// signature skill on its cooldown (today's configuration, no draw, no
// allocation). tied: two equal-priority skills, so every cast draws; the
// draw's rng.NewCombat allocates (known item of ISS-316, a platform
// contract change).
func BenchmarkRotation60(b *testing.B) {
	for _, c := range []struct {
		name string
		set  func() (map[build.SkillID]rotSkill, []build.SkillID)
	}{{"signature", eliteSkills}, {"tied", tiedSkills}} {
		b.Run(c.name, func(b *testing.B) { benchRotation(b, c.set) })
	}
}

func benchRotation(b *testing.B, set func() (map[build.SkillID]rotSkill, []build.SkillID)) {
	br, err := ai.New(testRules, flat{}, nil)
	if err != nil {
		b.Fatal(err)
	}
	skills, order := set()
	now := num.Millis(0)
	h := rotHost{host: host{ents: entity.NewTable()}, skills: skills, interval: 1800, now: &now}
	for i := range int64(60) {
		at := geom.Pt{X: i * 100_000, Y: 0}
		_, _ = h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1 + i), Alive: true, Move: move.NewMover(geom.Pt{X: at.X + 1500}, 0, 0)})
		m, _ := h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true, Home: entity.Home{Pos: at, ReturnRadius: 1 << 30},
			Mob: entity.Mob{Aggro: 8000, Leash: 1 << 30, Skills: order}, Move: move.NewMover(at, 0, 0)})
		setStat(m, attr.StatHPMax, 100_000)
		m.Combat.HP = 100_000
	}
	var hh ai.Host = h // box once: the scene is a pointer
	for range 400 {    // warm up: cooldown lists and scratch grown
		now += 50
		br.Step(hh, now)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		now += 50
		br.Step(hh, now)
	}
}
