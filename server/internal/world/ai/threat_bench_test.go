package ai_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// threatRig: 60 monsters fighting tank and dps, healer in reach (P2-A06).
// The host is handed out as a pointer: a struct host converted to
// ai.Host per call would allocate in the test, not in the brain.
func threatRig(tb testing.TB) (*ai.Brain, *host, []*entity.Entity, [3]*entity.Entity) {
	tb.Helper()
	rules := testRules
	rules.Threat.HealBPS, rules.Threat.TakenBPS = 5000, 2500
	br, err := ai.New(rules, flat{}, nil)
	if err != nil {
		tb.Fatal(err)
	}
	h := host{ents: entity.NewTable()}
	var pl [3]*entity.Entity
	for i := range pl {
		pl[i], _ = h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1 + i), Alive: true,
			Move: move.NewMover(geom.Pt{X: int64(i) * 1000}, 0, 0)})
	}
	var mobs []*entity.Entity
	for i := range int64(60) {
		at := geom.Pt{X: i * 500, Y: 2000}
		m, _ := h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true, Home: entity.Home{Pos: at, ReturnRadius: 1 << 30},
			Mob: entity.Mob{Aggro: 8000, Leash: 1 << 30, Skills: []build.SkillID{"n01_bite"}, Threat: make([]entity.ThreatEntry, 0, 4)}, Move: move.NewMover(at, 0, 0)})
		br.HitBy(h, m, pl[0], 100, num.RatioOne, 0)
		br.HitBy(h, m, pl[1], 100, num.RatioOne, 0)
		br.Healed(h, pl[2], pl[0], 1, 0)
		mobs = append(mobs, m)
	}
	return br, &h, mobs, pl
}

// The threat terms of one settlement (P2-A06): a hit with the class
// factor, the damage taken, and a heal that reaches every monster fighting
// the healed target (here all 60) allocate nothing once the rows exist.
func BenchmarkThreatTerms(b *testing.B) {
	br, h, mobs, pl := threatRig(b)
	now := num.Millis(0)
	b.ReportAllocs()
	for b.Loop() {
		now += 50
		m := mobs[int(now/50)%len(mobs)]
		br.HitBy(h, m, pl[0], 120, 3*num.RatioOne, now)
		br.Taken(h, m, pl[0], 80, now)
		br.Healed(h, pl[2], pl[0], 200, now)
	}
}

func TestThreatTermsAllocs(t *testing.T) {
	br, h, mobs, pl := threatRig(t)
	now := num.Millis(0)
	if a := testing.AllocsPerRun(100, func() {
		now += 50
		br.HitBy(h, mobs[0], pl[0], 120, 3*num.RatioOne, now)
		br.Taken(h, mobs[0], pl[0], 80, now)
		br.Healed(h, pl[2], pl[0], 200, now)
	}); a != 0 {
		t.Fatalf("threat terms allocate %v times", a)
	}
	if ai.Top(mobs[0]) == 0 || ai.Threat(mobs[1], pl[2].ID) == 0 {
		t.Fatal("no threat recorded")
	}
}
