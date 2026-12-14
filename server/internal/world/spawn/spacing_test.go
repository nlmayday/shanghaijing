package spawn_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// spacing is the min_spacing_m of the w01 normal bands (ISS-305④).
const spacing = 8000

// openPool is testPool moved off the blocked quarter: a whole 16 m circle,
// the size of the w01 band A circle.
func openPool() spawn.Pool {
	p := testPool()
	p.Circles = []mapdata.Circle{{ID: "sp_open", Center: geom.Pt{X: 50_000, Y: 30_000}, RadiusMM: 16_000, Enabled: true}}
	return p
}

func poolMonsters(ents *entity.Table, pool string) []*entity.Entity {
	var out []*entity.Entity
	for _, m := range monsters(ents) {
		if m.Alive && m.Home.Pool == pool {
			out = append(out, m)
		}
	}
	return out
}

// closestPair is the smallest distance² between two of ms.
func closestPair(ms []*entity.Entity) int64 {
	best := int64(-1)
	for i, a := range ms {
		for _, b := range ms[:i] {
			if d := geom.Dist2(a.Move.Pos(), b.Move.Pos()); best < 0 || d < best {
				best = d
			}
		}
	}
	return best
}

// ISS-305④: across many deaths and respawns, the living monsters of a pool
// with min_spacing_m stay at least that far apart, and the pool still
// fills to its alive limit.
func TestMinSpacingWithinPool(t *testing.T) {
	p := openPool()
	p.MinSpacing = spacing
	s := newSpawner(t, p)
	ents := entity.NewTable()
	check := func(at num.Millis) []*entity.Entity {
		ms := poolMonsters(ents, "pool_a")
		if d := closestPair(ms); d >= 0 && d < spacing*spacing {
			t.Fatalf("at %d: two pool monsters %d mm² apart, min spacing %d mm", at, d, spacing)
		}
		return ms
	}
	// Fill: no deaths for 5 s.
	at := num.Millis(0)
	for ; at < 5000; at += 50 {
		s.Step(at, ents)
		check(at)
	}
	if n := len(poolMonsters(ents, "pool_a")); n != 12 {
		t.Fatalf("%d of 12 alive after 5 s with 8 m spacing", n)
	}
	// Churn: one dies every second for 10 minutes.
	for step := 0; at < 605_000; at, step = at+50, step+1 {
		s.Step(at, ents)
		if ms := check(at); step%20 == 0 && len(ms) > 0 {
			ms[step%len(ms)].Alive = false
		}
	}
}

// The spacing is per pool: monsters of another pool sharing the circle are
// not held off, so two pools of 12 fill the same 16 m circle.
func TestMinSpacingOnlySamePool(t *testing.T) {
	a, b := openPool(), openPool()
	b.ID = "pool_b"
	a.MinSpacing, b.MinSpacing = spacing, spacing
	s := newSpawner(t, a, b)
	ents := entity.NewTable()
	for at := num.Millis(0); at < 60_000; at += 50 {
		s.Step(at, ents)
	}
	as, bs := poolMonsters(ents, "pool_a"), poolMonsters(ents, "pool_b")
	if len(as) != 12 || len(bs) != 12 {
		t.Fatalf("pools filled to %d and %d, want 12 each", len(as), len(bs))
	}
	if d := closestPair(append(append([]*entity.Entity{}, as...), bs...)); d >= spacing*spacing {
		t.Fatalf("closest cross-pool pair %d mm²: other pools' monsters were spaced too", d)
	}
}

// A monster that has no legal spaced point waits for the next step: the
// spawn stays owed, the hourly budget is not used, and the step returns.
func TestMinSpacingRetriesNextStep(t *testing.T) {
	p := testPool()
	p.AliveLimit, p.MinSpacing = 2, spacing
	p.Circles = []mapdata.Circle{{ID: "sp_small", Center: geom.Pt{X: 50_000, Y: 30_000}, RadiusMM: 3000, Enabled: true}}
	s := newSpawner(t, p)
	ents := entity.NewTable()
	for at := num.Millis(0); at < 5000; at += 50 {
		s.Step(at, ents)
	}
	if st, _ := s.Stats("pool_a"); st.Alive != 1 || st.Pending != 1 || st.UsedThisHour != 1 || st.NextDue != 0 {
		t.Fatalf("stats %+v: want 1 alive, 1 owed since step 0, budget used 1", st)
	}
	first := poolMonsters(ents, "pool_a")[0]
	first.Alive = false
	s.Step(5000, ents)
	ms := poolMonsters(ents, "pool_a")
	if st, _ := s.Stats("pool_a"); len(ms) != 1 || ms[0].ID == first.ID || st.UsedThisHour != 2 || st.Pending != 1 {
		t.Fatalf("after the death: %d alive, stats %+v; the owed spawn should take the freed room", len(ms), st)
	}
}

// ISS-304: a pool point closer than the margin to a safe zone is refused
// for formal pools; dev_only pools (the dev training spot, which moves with
// the w01 hash change) keep only the in-safe-zone rule.
func TestSafeMarginDevOnlyExempt(t *testing.T) {
	pl := spawn.PlacementFrom(bind.WorldRuntime{SpawnClearance: 1000, SpawnSafeZoneMargin: 18_000, SpawnMaxAttempts: 32})
	near := []mapdata.Circle{{ID: "sp_near", Center: geom.Pt{X: safeEdge + 10_000, Y: 30_000}, RadiusMM: 3000, Enabled: true}}
	formal, dev := testPool(), testPool()
	formal.AliveLimit, formal.Circles = 3, near
	dev.ID, dev.AliveLimit, dev.Circles, dev.DevOnly = "pool_dev", 3, near, true
	s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{formal, dev}, Templates: templates, Space: field{}, Builder: builder{}, Placement: pl, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	for at := num.Millis(0); at < 2000; at += 50 {
		s.Step(at, ents)
	}
	if n := len(poolMonsters(ents, "pool_a")); n != 0 {
		t.Fatalf("formal pool spawned %d monsters within the 18 m safe-zone margin", n)
	}
	ms := poolMonsters(ents, "pool_dev")
	if len(ms) != 3 {
		t.Fatalf("dev_only pool spawned %d of 3 near the safe zone", len(ms))
	}
	for _, m := range ms {
		if m.Move.Pos().X <= safeEdge {
			t.Fatalf("dev monster at %v inside the safe zone", m.Move.Pos())
		}
	}
}
