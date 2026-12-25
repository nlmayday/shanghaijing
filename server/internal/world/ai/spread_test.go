package ai_test

import (
	"math"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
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
	spreadRange = num.Millimetres(2000) // host.SkillInfo
)

var spreadRules = func() ai.Rules {
	r := testRules
	r.Spread = ai.Spread{Slots: 8, Ring: 8000, Min: spreadMin}
	r.Contact = contactMin
	return r
}()

// contactMin is the player's and a monster's body radius (0.5 m each).
const contactMin = num.Millimetres(1000)

// contactRules chase without spreading but with the body floor.
var contactRules = func() ai.Rules {
	r := testRules
	r.Contact = contactMin
	return r
}()

// SkillInfo overrides the shared test host's fixed 2 m when rng is set.
func (h castHost) SkillInfo(build.SkillID) (ai.SkillInfo, bool) {
	if h.rng > 0 {
		return ai.SkillInfo{Range: h.rng, Weight: 1}, true
	}
	return ai.SkillInfo{Range: spreadRange, Weight: 1}, true
}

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
	rng  num.Millimetres // the skill range; 0 = spreadRange
}

func (h castHost) Cast(e *entity.Entity, _ build.SkillID, _ entity.ID) pb.ErrorCode {
	h.cast[e.ID] = true
	return 0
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
			Mob: entity.Mob{Aggro: 12_000, Leash: 1 << 30, Skills: []build.SkillID{"n01_bite"}}, Move: move.NewMover(at, 0, 0)})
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

// Body floor (ISS-169, trial-play report: a fox stood 0.3 m from the
// character): a monster never strikes closer than the two body radii.

// strikeDistances runs ticks and returns every distance to the player at
// which a monster struck.
func strikeDistances(g *spreadRig, ticks int) (ds []int64, struck map[entity.ID]bool) {
	struck = map[entity.ID]bool{}
	for range ticks {
		cast := g.tick()
		for _, m := range g.mobs {
			if cast[m.ID] {
				ds = append(ds, geom.Dist2(m.Move.Pos(), g.pl.Move.Pos()))
				struck[m.ID] = true
			}
		}
	}
	return ds, struck
}

func checkBodyFloor(t *testing.T, ds []int64) {
	t.Helper()
	lim := int64(contactMin) * int64(contactMin)
	for _, d := range ds {
		if d < lim {
			t.Fatalf("a monster struck at %d mm^2 from the player, closer than the body radii %d mm", d, contactMin)
		}
	}
}

// A player who walks into a monster's body does not push it away and does
// not make it step back (that would let a player stand inside a monster
// and never be hit): inside its range it strikes where it stands.
func TestContactOverlappingMonsterStrikesInPlace(t *testing.T) {
	at := geom.Pt{X: centre.X + 300, Y: centre.Y}
	g := newSpreadRig(t, contactRules, flat{}, []geom.Pt{at})
	cast := g.tick()
	if !cast[g.mobs[0].ID] {
		t.Fatal("the overlapping monster did not strike on the first tick")
	}
	for range 40 {
		g.tick()
	}
	if p := g.mobs[0].Move.Pos(); p != at {
		t.Fatalf("the monster moved from %v to %v", at, p)
	}
}

// walkInto moves the player step mm towards m (onto it at the end).
func walkInto(pl, m *entity.Entity, step int64) {
	v := geom.Sub(m.Move.Pos(), pl.Move.Pos())
	d2 := geom.Dot(v, v)
	if d2 <= step*step {
		pl.Move.Place(m.Move.Pos())
		return
	}
	d := math.Sqrt(float64(d2))
	p := pl.Move.Pos()
	pl.Move.Place(geom.Pt{X: p.X + int64(float64(v.X)*float64(step)/d), Y: p.Y + int64(float64(v.Y)*float64(step)/d)})
}

// A player who keeps walking into the monster for 10 s is struck as often
// as one standing at a normal distance.
func TestContactPlayerWalkingInGetsStruckAsOften(t *testing.T) {
	count := func(approach bool) int {
		g := newSpreadRig(t, contactRules, flat{}, []geom.Pt{{X: centre.X + 1500, Y: centre.Y}})
		n := 0
		for range 200 { // 10 s of 50 ms ticks
			if approach {
				walkInto(g.pl, g.mobs[0], 150)
			}
			if g.tick()[g.mobs[0].ID] {
				n++
			}
		}
		return n
	}
	normal, walking := count(false), count(true)
	if normal == 0 {
		t.Fatal("the control monster never struck")
	}
	if walking != normal {
		t.Fatalf("a player walking into the monster was struck %d times in 10 s, a player at a normal distance %d", walking, normal)
	}
}

// A lone monster arriving from afar strikes at the body distance or
// farther when its range is just above the floor.
func TestContactSingleChaserStrikesOutsideBodies(t *testing.T) {
	g := newSpreadRig(t, contactRules, flat{}, []geom.Pt{{X: centre.X + 6000, Y: centre.Y}})
	g.h.rng = 1200
	ds, struck := strikeDistances(g, 200)
	checkBodyFloor(t, ds)
	if !struck[g.mobs[0].ID] {
		t.Fatal("the monster never struck")
	}
}

// With a short range the ring (80% of it) would be inside the bodies: five
// chasers take a ring no smaller than the body distance, every one still
// inside its range, apart from each other, and striking.
func TestContactFiveSpreadChasersStayOutsideBodies(t *testing.T) {
	g := newSpreadRig(t, spreadRules, flat{}, cluster(5))
	g.h.rng = 1200
	ds, struck := strikeDistances(g, 200)
	checkBodyFloor(t, ds)
	lim := int64(g.h.rng) * int64(g.h.rng)
	for i, m := range g.mobs {
		d := geom.Dist2(m.Move.Pos(), g.pl.Move.Pos())
		if d < int64(contactMin)*int64(contactMin) {
			t.Errorf("monster %d settled %d mm^2 from the player, inside the bodies", i, d)
		}
		if d > lim {
			t.Errorf("monster %d settled %d mm^2 from the player, out of range %d", i, d, g.h.rng)
		}
		if !struck[m.ID] {
			t.Errorf("monster %d never struck", i)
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
				Mob: entity.Mob{Aggro: 12_000, Leash: 1 << 30, Skills: []build.SkillID{"n01_bite"}}, Move: move.NewMover(geom.Pt{X: at.X + 1500 + k*30, Y: at.Y}, 0, 0)})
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
