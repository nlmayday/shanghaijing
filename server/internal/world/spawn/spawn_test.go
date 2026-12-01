package spawn_test

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// field is open ground with a safe zone west of x = safeEdge and a blocked
// square north-east of the pool centre.
type field struct{}

const safeEdge = 10_000

func (field) Standable(p geom.Pt) bool { return !(p.X > 50_000 && p.Y > 50_000) }
func (field) NearSafeZone(p geom.Pt, margin int64) bool {
	return p.X <= safeEdge+margin
}

// builder makes bare living monsters.
type builder struct{}

func (builder) Monster(t spawn.Template, at geom.Pt) (entity.Entity, error) {
	return entity.Entity{Kind: entity.Monster, Template: t.ID, Alive: true, Profile: entity.Profile{Rank: t.Rank},
		Move: move.NewMover(at, 0, 0)}, nil
}

// testPool is a 12-monster pool in a 16 m circle at (50 m, 50 m), whose
// west edge (34 m) is 24 m from the safe zone.
func testPool() spawn.Pool {
	p := spawn.Pool{ID: "pool_a", Monsters: []string{"m101", "m102"}, AliveLimit: 12, ReturnRadius: 20_000, Budget: 1800,
		Circles: []mapdata.Circle{{ID: "sp_a", Center: geom.Pt{X: 50_000, Y: 50_000}, RadiusMM: 16_000, Enabled: true}}}
	p.Window.Lo, p.Window.Hi = 8000, 12_000
	return p
}

// testPlacement is WORLD-RUNTIME-V1's current placement (1 m, 5 m, 32).
var testPlacement = spawn.PlacementFrom(bind.WorldRuntime{SpawnClearance: 1000, SpawnSafeZoneMargin: 5000, SpawnMaxAttempts: 32})

// A spawner without placement rules is refused (no code default).
func TestPlacementRequired(t *testing.T) {
	if testPlacement != (spawn.Placement{Clearance: 1000, SafeMargin: 5000, Attempts: 32}) {
		t.Fatalf("placement %+v", testPlacement)
	}
	if _, err := spawn.New(spawn.Config{Templates: templates, Space: field{}, Builder: builder{}}); !errors.Is(err, spawn.ErrConfig) {
		t.Fatalf("no placement: %v", err)
	}
}

var templates = map[string]spawn.Template{
	"m101": {ID: "m101", Rank: "NORMAL_MELEE", Node: 1, MoveSpeed: 3000},
	"m102": {ID: "m102", Rank: "NORMAL_MELEE", Node: 1, MoveSpeed: 3000},
}

func newSpawner(t *testing.T, pools ...spawn.Pool) *spawn.Spawner {
	t.Helper()
	s, err := spawn.New(spawn.Config{Pools: pools, Templates: templates, Space: field{}, Builder: builder{}, Placement: testPlacement, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func monsters(ents *entity.Table) []*entity.Entity {
	var out []*entity.Entity
	for _, e := range ents.All() {
		if e.Kind == entity.Monster {
			out = append(out, e)
		}
	}
	return out
}

// The first step fills the pool to its alive limit and never above it.
func TestFillsToAliveLimit(t *testing.T) {
	s := newSpawner(t, testPool())
	ents := entity.NewTable()
	for at := num.Millis(0); at < 60_000; at += 50 {
		s.Step(at, ents)
		if n := len(monsters(ents)); n > 12 {
			t.Fatalf("at %d: %d monsters, limit 12", at, n)
		}
	}
	if st, _ := s.Stats("pool_a"); st.Alive != 12 || st.Pending != 0 || st.UsedThisHour != 12 {
		t.Fatalf("stats %+v", st)
	}
	if len(monsters(ents)) != 12 {
		t.Fatalf("%d monsters, want 12", len(monsters(ents)))
	}
	for _, m := range monsters(ents) {
		if m.Home.Pool != "pool_a" || m.Home.ReturnRadius != 20_000 || m.Home.Pos != m.Move.Pos() {
			t.Fatalf("home %+v at %v", m.Home, m.Move.Pos())
		}
	}
}

// dummyBuilder also builds training dummies.
type dummyBuilder struct{ builder }

func (dummyBuilder) TrainingDummy(at geom.Pt, hp int64) (entity.Entity, error) {
	return entity.Entity{Kind: entity.Dummy, Template: "training_dummy", Alive: true, Combat: entity.Combat{HP: hp},
		Move: move.NewMover(at, 0, 0)}, nil
}

func dummies(ents *entity.Table) []*entity.Entity {
	var out []*entity.Entity
	for _, e := range ents.All() {
		if e.Kind == entity.Dummy {
			out = append(out, e)
		}
	}
	return out
}

// A dev training pool places its training dummies once, on the first
// step, inside its circle, marked to revive; they are never reaped or
// replaced and do not count toward the alive limit.
func TestTrainingDummiesPlacedOnce(t *testing.T) {
	p := testPool()
	p.AliveLimit, p.Dummies, p.DummyHP = 3, 2, 50_000
	s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: templates, Space: field{}, Builder: dummyBuilder{},
		Placement: testPlacement, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	s.Step(0, ents)
	ds := dummies(ents)
	if len(ds) != 2 || len(monsters(ents)) != 3 {
		t.Fatalf("%d dummies, %d monsters", len(ds), len(monsters(ents)))
	}
	for _, d := range ds {
		if !d.Revives || d.Combat.HP != 50_000 || !geom.InCircle(p.Circles[0].Center, p.Circles[0].RadiusMM, d.Move.Pos()) {
			t.Fatalf("dummy %+v at %v", d, d.Move.Pos())
		}
	}
	ds[0].Alive = false
	for at := num.Millis(50); at < 30_000; at += 50 {
		s.Step(at, ents)
	}
	if got := dummies(ents); len(got) != 2 {
		t.Fatalf("after a dummy died: %d dummies (reaped or replaced)", len(got))
	}
	if st, _ := s.Stats("pool_a"); st.Alive != 3 {
		t.Fatalf("stats %+v", st)
	}
}

// A pool with dummies needs a builder that can build them.
func TestTrainingDummiesNeedBuilder(t *testing.T) {
	p := testPool()
	p.Dummies, p.DummyHP = 2, 50_000
	if _, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: templates, Space: field{}, Builder: builder{},
		Placement: testPlacement}); !errors.Is(err, spawn.ErrConfig) {
		t.Fatalf("pool with dummies and a monster-only builder: %v", err)
	}
	p.DummyHP = 0
	if _, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: templates, Space: field{}, Builder: dummyBuilder{},
		Placement: testPlacement}); !errors.Is(err, spawn.ErrConfig) {
		t.Fatalf("dummies without HP: %v", err)
	}
}

// A dead monster's replacement spawns within the respawn window after the
// death (fixed seed): its spawn time falls between the lower and upper
// bounds, and the draws differ between deaths.
func TestRespawnWithinWindow(t *testing.T) {
	s := newSpawner(t, testPool())
	ents := entity.NewTable()
	s.Step(0, ents)
	delays := map[num.Millis]bool{}
	at := num.Millis(0)
	for round := range 20 {
		victim := monsters(ents)[round%12]
		victim.Alive = false
		diedAt := at + 50
		var spawned num.Millis
		for at += 50; at < diedAt+20_000; at += 50 {
			s.Step(at, ents)
			if len(monsters(ents)) == 12 {
				spawned = at
				break
			}
		}
		if spawned == 0 {
			t.Fatalf("round %d: no respawn within 20 s", round)
		}
		if d := spawned - diedAt; d < 8000 || d > 12_000+50 {
			t.Fatalf("round %d: respawn %d ms after the death, window 8–12 s", round, d)
		}
		delays[spawned-diedAt] = true
		if _, ok := ents.Get(victim.ID); ok {
			t.Fatal("dead monster left in the table")
		}
	}
	if len(delays) < 5 {
		t.Fatalf("respawn delays %v: not drawn", delays)
	}
}

// Spawn points are legal empty points of the pool's circles: inside the
// circle, standable, away from the safe zone and from players and other
// monsters; no two monsters of a pool share a point.
func TestSpawnPointsLegal(t *testing.T) {
	p := testPool()
	p.Circles[0].Center = geom.Pt{X: 30_000, Y: 50_000} // west edge 4 m from the safe zone, inside its margin
	s := newSpawner(t, p)
	ents := entity.NewTable()
	player, _ := ents.Add(entity.Entity{Kind: entity.Player, Character: 1, Alive: true, Move: move.NewMover(geom.Pt{X: 30_000, Y: 50_000}, 0, 0)})
	s.Step(0, ents)
	ms := monsters(ents)
	if len(ms) != 12 {
		t.Fatalf("%d spawned", len(ms))
	}
	for i, m := range ms {
		pos := m.Move.Pos()
		if !geom.InCircle(p.Circles[0].Center, p.Circles[0].RadiusMM, pos) || !(field{}).Standable(pos) {
			t.Fatalf("monster at %v outside the circle or blocked", pos)
		}
		if pos.X <= safeEdge+int64(testPlacement.SafeMargin) {
			t.Fatalf("monster at %v within the safe-zone margin", pos)
		}
		c := int64(testPlacement.Clearance)
		if geom.Dist2(pos, player.Move.Pos()) < c*c {
			t.Fatalf("monster at %v on the player", pos)
		}
		for _, o := range ms[:i] {
			if geom.Dist2(pos, o.Move.Pos()) < c*c {
				t.Fatalf("monsters at %v and %v overlap", pos, o.Move.Pos())
			}
		}
	}
}

// When the hourly budget is used up, spawns wait for the next hour: no
// more than the budget per hour, whatever the population.
func TestBudgetDefers(t *testing.T) {
	for _, players := range []int{0, 60} {
		p := testPool()
		p.AliveLimit, p.Budget = 3, 5
		s := newSpawner(t, p)
		ents := entity.NewTable()
		for i := range players {
			_, _ = ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(i + 1), Alive: true,
				Move: move.NewMover(geom.Pt{X: 200_000, Y: int64(i) * 2000}, 0, 0)})
		}
		spawnsByHour := map[num.Millis]int{}
		seen := map[entity.ID]bool{}
		for at := num.Millis(0); at < 2*3_600_000+60_000; at += 50 {
			s.Step(at, ents)
			for _, m := range monsters(ents) {
				if !seen[m.ID] {
					seen[m.ID] = true
					spawnsByHour[at/3_600_000]++
				}
				m.Alive = false // killed at once
			}
		}
		for h, n := range spawnsByHour {
			if n > 5 {
				t.Fatalf("players %d hour %d: %d spawns, budget 5", players, h, n)
			}
		}
		if spawnsByHour[0] != 5 || spawnsByHour[1] != 5 || spawnsByHour[2] == 0 {
			t.Fatalf("players %d: spawns by hour %v, want 5, 5 and the deferred ones at the next hour", players, spawnsByHour)
		}
	}
}

func TestNewRejectsBadPools(t *testing.T) {
	p := testPool()
	p.Monsters = []string{"nope"}
	if _, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: templates, Space: field{}, Builder: builder{}, Placement: testPlacement}); !errors.Is(err, spawn.ErrConfig) {
		t.Fatalf("unknown template accepted: %v", err)
	}
	p = testPool()
	p.AliveLimit = 0
	if _, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: templates, Space: field{}, Builder: builder{}, Placement: testPlacement}); !errors.Is(err, spawn.ErrConfig) {
		t.Fatalf("pool without limit accepted: %v", err)
	}
}
