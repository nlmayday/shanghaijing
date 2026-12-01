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

// Spreading chasers (follow-up of P1-A14, ISS-173): monsters chasing one
// target keep apart on ring slots and still strike from inside their range.

const (
	spreadMin   = num.Millimetres(1000) // two monster bodies (0.5 m each)
	spreadRange = num.Millimetres(2000) // host.SkillRange
)

var spreadRules = func() ai.Rules {
	r := testRules
	r.Spread = ai.Spread{Slots: 8, Ring: 8000, Min: spreadMin}
	return r
}()

// centre is where the player stands, far enough from the map's origin for
// every slot to be on the map.
var centre = geom.Pt{X: 50_000, Y: 50_000}

// walls are unstandable boxes (min and max corner) on an otherwise flat map.
type walls [][2]geom.Pt

func (w walls) Size() geom.Pt                    { return geom.Pt{X: 1 << 40, Y: 1 << 40} }
func (w walls) SegmentBlocked(_, _ geom.Pt) bool { return false }
func (w walls) Standable(p geom.Pt) bool {
	for _, b := range w {
		if geom.InBox(p, b[0], b[1]) {
			return false
		}
	}
	return true
}

// castHost records the monsters whose cast started in the last tick.
type castHost struct {
	host
	cast map[entity.ID]bool
}

func (h castHost) Cast(e *entity.Entity, _ build.SkillID, _ entity.ID) bool {
	h.cast[e.ID] = true
	return true
}

type spreadRig struct {
	t    *testing.T
	br   *ai.Brain
	h    castHost
	terr move.Terrain
	pl   *entity.Entity
	mobs []*entity.Entity
	now  num.Millis
}

// newSpreadRig puts a player at the origin and a monster at each of from.
func newSpreadRig(t *testing.T, r ai.Rules, terr move.Terrain, from []geom.Pt) *spreadRig {
	t.Helper()
	br, err := ai.New(r, terr, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := &spreadRig{t: t, br: br, terr: terr, h: castHost{host: host{ents: entity.NewTable()}, cast: map[entity.ID]bool{}}}
	if g.pl, err = g.h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1), Alive: true, Move: move.NewMover(centre, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	for _, at := range from {
		m, err := g.h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true, Home: entity.Home{Pos: at},
			Mob: entity.Mob{Aggro: 12_000, Leash: 1 << 30, Skill: "n01_bite"}, Move: move.NewMover(at, 0, 0)})
		if err != nil {
			t.Fatal(err)
		}
		i, _ := attr.StatMoveSpeed.Index()
		m.Stats.Values[i] = 3000
		g.mobs = append(g.mobs, m)
	}
	return g
}

// tick runs one 50 ms tick and returns the monsters that cast in it.
func (g *spreadRig) tick() map[entity.ID]bool {
	g.now += 50
	clear(g.h.cast)
	for _, m := range g.mobs {
		m.Move.Step(g.now, m.Speed(), g.terr, m.Lock())
	}
	g.br.Step(g.h, g.now)
	return g.h.cast
}

// cluster is n monsters about 6 m east of the player, 50 mm apart: the pile
// seen on the live server.
func cluster(n int) []geom.Pt {
	pts := make([]geom.Pt, n)
	for i := range pts {
		pts[i] = geom.Pt{X: centre.X + 6000 + int64(i)*50, Y: centre.Y + int64(i%2)*40}
	}
	return pts
}

// Five monsters chasing one player settle at least Min apart, every one
// inside its range, and every one strikes.
func TestSpreadFiveChasersKeepApartAndStrike(t *testing.T) {
	g := newSpreadRig(t, spreadRules, flat{}, cluster(5))
	var last map[entity.ID]bool
	for range 200 {
		last = g.tick()
	}
	checkSettled(t, g, last)
}

func checkSettled(t *testing.T, g *spreadRig, last map[entity.ID]bool) {
	t.Helper()
	for i, a := range g.mobs {
		if d := geom.Dist2(a.Move.Pos(), g.pl.Move.Pos()); d > int64(spreadRange)*int64(spreadRange) {
			t.Errorf("monster %d is %d mm^2 from the player, out of range %d", i, d, spreadRange)
		}
		if !last[a.ID] {
			t.Errorf("monster %d did not strike in the last tick", i)
		}
		if !g.terr.Standable(a.Move.Pos()) {
			t.Errorf("monster %d stands at %v, not standable", i, a.Move.Pos())
		}
		for j := i + 1; j < len(g.mobs); j++ {
			if d := geom.Dist2(a.Move.Pos(), g.mobs[j].Move.Pos()); d < int64(spreadMin)*int64(spreadMin) {
				t.Errorf("monsters %d and %d at %v and %v are closer than %d mm", i, j, a.Move.Pos(), g.mobs[j].Move.Pos(), spreadMin)
			}
		}
	}
}

// A monster that chases alone behaves as before: spreading changes nothing
// for it, tick by tick.
func TestSpreadAloneMatchesNoSpread(t *testing.T) {
	on := newSpreadRig(t, spreadRules, flat{}, cluster(1))
	off := newSpreadRig(t, testRules, flat{}, cluster(1))
	for k := range 200 {
		a, b := on.tick(), off.tick()
		if on.mobs[0].Move.Pos() != off.mobs[0].Move.Pos() || len(a) != len(b) {
			t.Fatalf("tick %d: with spread %v (cast %v), without %v (cast %v)", k, on.mobs[0].Move.Pos(), a, off.mobs[0].Move.Pos(), b)
		}
	}
	if !off.h.cast[off.mobs[0].ID] {
		t.Fatal("the lone monster never struck")
	}
}

// Slots that are not standable fall back to the nearest standable one: a
// box on the east slot (1600, 0) makes it unusable, and the chasers coming
// from the east settle on the neighbouring slots.
func TestSpreadWallFallsBackToStandableSlots(t *testing.T) {
	w := walls{{{X: centre.X + 1400, Y: centre.Y - 200}, {X: centre.X + 1800, Y: centre.Y + 200}}}
	g := newSpreadRig(t, spreadRules, w, cluster(4))
	var last map[entity.ID]bool
	for range 300 {
		last = g.tick()
	}
	checkSettled(t, g, last)
}

// The same input gives the same positions.
func TestSpreadDeterministic(t *testing.T) {
	run := func() []geom.Pt {
		g := newSpreadRig(t, spreadRules, flat{}, cluster(5))
		for range 100 {
			g.tick()
		}
		var ps []geom.Pt
		for _, m := range g.mobs {
			ps = append(ps, m.Move.Pos())
		}
		return ps
	}
	a, b := run(), run()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("monster %d: %v then %v", i, a[i], b[i])
		}
	}
}

// BenchmarkSpreadCrowd60 is the AI phase with 60 monsters, ten on each of
// six players, all inside their range: every decision of a crowded monster
// scans the entity table (compare BenchmarkChase60).
func BenchmarkSpreadCrowd60(b *testing.B) {
	br, err := ai.New(spreadRules, flat{}, nil)
	if err != nil {
		b.Fatal(err)
	}
	h := &castHost{host: host{ents: entity.NewTable()}, cast: map[entity.ID]bool{}} // a pointer: no boxing per Step
	var mobs []*entity.Entity
	for p := range int64(6) {
		at := geom.Pt{X: centre.X + p*100_000, Y: centre.Y}
		if _, err := h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1 + p), Alive: true, Move: move.NewMover(at, 0, 0)}); err != nil {
			b.Fatal(err)
		}
		for k := range int64(10) {
			m, err := h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true, Home: entity.Home{Pos: at},
				Mob: entity.Mob{Aggro: 12_000, Leash: 1 << 30, Skill: "n01_bite"}, Move: move.NewMover(geom.Pt{X: at.X + 1500 + k*30, Y: at.Y}, 0, 0)})
			if err != nil {
				b.Fatal(err)
			}
			i, _ := attr.StatMoveSpeed.Index()
			m.Stats.Values[i] = 3000
			mobs = append(mobs, m)
		}
	}
	now := num.Millis(0)
	for range 200 { // settle on the slots
		now += 50
		for _, m := range mobs {
			m.Move.Step(now, m.Speed(), flat{}, m.Lock())
		}
		br.Step(h, now)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		now += 50
		b.StopTimer()
		for _, m := range mobs {
			m.Move.Step(now, m.Speed(), flat{}, m.Lock())
		}
		b.StartTimer()
		br.Step(h, now)
	}
}

func TestSpreadRulesValidate(t *testing.T) {
	r := spreadRules
	r.Spread.Ring = 0
	if err := r.Validate(); err == nil {
		t.Error("zero ring with slots accepted")
	}
	r = spreadRules
	r.Spread.Slots = 65
	if err := r.Validate(); err == nil {
		t.Error("65 slots accepted")
	}
	r = testRules // no spreading
	if err := r.Validate(); err != nil {
		t.Error(err)
	}
}
