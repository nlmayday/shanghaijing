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

// leftHost records the monsters that left combat (leash reset).
type leftHost struct {
	host
	left *[]entity.ID
}

func (h leftHost) GaveUp(e *entity.Entity) { *h.left = append(*h.left, e.ID) }

// patrolRoute is a three-vertex route along x (mm).
var patrolRoute = []geom.Pt{{X: 0}, {X: 20_000}, {X: 40_000}}

func patrolMob(t testing.TB, h leftHost) *entity.Entity {
	t.Helper()
	m, err := h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true,
		Home: entity.Home{Pos: patrolRoute[0], ReturnRadius: 25_000, Route: patrolRoute},
		Mob:  entity.Mob{Aggro: 12_000, Leash: 30_000, Skills: []build.SkillID{"n01_bite"}, Patrol: patrolRoute},
		Move: move.NewMover(patrolRoute[0], 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	i, _ := attr.StatMoveSpeed.Index()
	m.Stats.Values[i] = 4000
	return m
}

func newLeftHost() leftHost {
	return leftHost{host: host{ents: entity.NewTable()}, left: new([]entity.ID)}
}

// run steps the brain and the monsters' motion every 50 ms until end.
func run(b *ai.Brain, h leftHost, now *num.Millis, end num.Millis, each func()) {
	for *now < end {
		*now += 50
		for _, e := range h.ents.All() {
			if e.Kind == entity.Monster {
				e.Move.Step(*now, e.Speed(), flat{}, e.Lock())
			}
		}
		b.Step(h, *now)
		if each != nil {
			each()
		}
	}
}

// 03_content/10 §5.1 稀有巡游: an idle rare walks its route vertex by
// vertex and back (the route is open), never resting at home.
func TestRarePatrolsAlongRoute(t *testing.T) {
	b, err := ai.New(testRules, flat{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := newLeftHost()
	m := patrolMob(t, h)
	var visits []int64
	now := num.Millis(0)
	run(b, h, &now, 40_000, func() {
		p := m.Move.Pos()
		for _, v := range patrolRoute {
			if p == v && (len(visits) == 0 || visits[len(visits)-1] != v.X) {
				visits = append(visits, v.X)
			}
		}
		if p.Y != 0 || p.X < 0 || p.X > 40_000 {
			t.Fatalf("left the route at %v", p)
		}
	})
	want := []int64{0, 20_000, 40_000, 20_000, 0, 20_000, 40_000}
	if len(visits) < len(want) {
		t.Fatalf("visited %v, want at least %v", visits, want)
	}
	for i := range want {
		if visits[i] != want[i] {
			t.Fatalf("visited %v, want %v first", visits, want)
		}
	}
}

// A patrolling rare engages a player in its aggro radius and leaves the
// route there; the legal zone is the route plus the return radius, not a
// circle round its birth point; once outside it for the leash time it
// gives up (leash reset reported to the host), walks back to where it left
// the route and patrols again.
func TestRareLeashesToRoute(t *testing.T) {
	b, err := ai.New(testRules, flat{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := newLeftHost()
	m := patrolMob(t, h)
	now := num.Millis(0)
	run(b, h, &now, 2_500, nil) // walking towards x = 20 m
	leave := m.Move.Pos()
	pl, err := h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1), Alive: true,
		Move: move.NewMover(geom.Pt{X: leave.X + 5_000, Y: 3_000}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	run(b, h, &now, now+100, nil)
	// The motion steps once more before the brain engages: the leave point
	// is where it stood then, on the route just past leave.
	if m.Mob.State != entity.MobChase || m.Home.Pos.Y != 0 || m.Home.Pos.X < leave.X || m.Home.Pos.X > leave.X+1000 {
		t.Fatalf("state %d home %v, want chasing with home at the leave point near %v", m.Mob.State, m.Home.Pos, leave)
	}
	leave = m.Home.Pos
	// Along the route 30 m from the leave point, but within 25 m of the
	// route: still a legal zone.
	pl.Move.Place(geom.Pt{X: 38_000, Y: 10_000})
	m.Move.Place(geom.Pt{X: 36_000, Y: 10_000})
	run(b, h, &now, now+4_000, func() { m.Move.Place(geom.Pt{X: 36_000, Y: 10_000}) })
	if m.Mob.State != entity.MobChase || len(*h.left) != 0 {
		t.Fatalf("gave up inside the route zone: state %d left %v", m.Mob.State, *h.left)
	}
	// 26 m off the route: out of the zone, gives up after OutOfZone.
	pl.Move.Place(geom.Pt{X: 20_000, Y: 28_000})
	m.Move.Place(geom.Pt{X: 20_000, Y: 26_000})
	run(b, h, &now, now+testRules.OutOfZone+200, func() {
		if m.Mob.State == entity.MobChase {
			m.Move.Place(geom.Pt{X: 20_000, Y: 26_000})
		}
	})
	if m.Mob.State != entity.MobReturn || len(*h.left) != 1 || (*h.left)[0] != m.ID {
		t.Fatalf("state %d left %v, want returning and one leash reset", m.Mob.State, *h.left)
	}
	pl.Move.Place(geom.Pt{X: 900_000, Y: 900_000})
	run(b, h, &now, now+15_000, nil)
	if m.Mob.State != entity.MobIdle {
		t.Fatalf("state %d after the walk home", m.Mob.State)
	}
	start := m.Move.Pos()
	if m.Home.Pos != leave {
		t.Fatalf("home moved to %v, want the leave point %v", m.Home.Pos, leave)
	}
	run(b, h, &now, now+3_000, nil)
	if p := m.Move.Pos(); p == start || p.Y != 0 {
		t.Fatalf("did not resume the patrol: %v → %v", start, p)
	}
}

// BenchmarkPatrol60 is the AI phase with 60 rares walking their routes
// (P2-A10: no allocation per decision).
func BenchmarkPatrol60(b *testing.B) {
	br, err := ai.New(testRules, flat{}, nil)
	if err != nil {
		b.Fatal(err)
	}
	h := newLeftHost()
	var mobs []*entity.Entity
	for i := range int64(60) {
		route := []geom.Pt{{X: 0, Y: i * 100_000}, {X: 20_000, Y: i * 100_000}, {X: 40_000, Y: i * 100_000}}
		m, _ := h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true,
			Home: entity.Home{Pos: route[0], ReturnRadius: 25_000, Route: route},
			Mob:  entity.Mob{Aggro: 12_000, Leash: 30_000, Skills: []build.SkillID{"n01_bite"}, Patrol: route},
			Move: move.NewMover(route[0], 0, 0)})
		i, _ := attr.StatMoveSpeed.Index()
		m.Stats.Values[i] = 4000
		mobs = append(mobs, m)
	}
	now := num.Millis(0)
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
