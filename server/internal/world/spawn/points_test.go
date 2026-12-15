package spawn_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// ISS-305④ density plan 1: a band spawns on fixed 1 m points, one living
// monster per point (03_content/10§5.1 "随机取合法空点").

// latticePool is a 12-monster pool on 18 points of radius 1 m laid 10 m
// apart in three rows of six, in open ground.
func latticePool() spawn.Pool {
	p := testPool()
	p.Circles = nil
	for row := range 3 {
		for col := range 6 {
			c := geom.Pt{X: 60_000 + int64(col)*10_000 + int64(row%2)*5000, Y: 10_000 + int64(row)*8660}
			p.Circles = append(p.Circles, mapdata.Circle{ID: fmt.Sprintf("pt_%d_%d", row, col), Center: c, RadiusMM: 1000, Enabled: true})
		}
	}
	p.OnePerPoint = true
	return p
}

// occupancy counts the pool's living monsters by the point their home
// (spawn position) lies in; a home in no point counts under "".
func occupancy(p spawn.Pool, ms []*entity.Entity) map[string]int {
	out := map[string]int{}
	for _, m := range ms {
		id := ""
		for _, c := range p.Circles {
			if geom.InCircle(c.Center, c.RadiusMM, m.Home.Pos) {
				id = c.ID
			}
		}
		out[id]++
	}
	return out
}

// Across fill and many deaths: every monster spawns inside one of the
// points, no point holds two living monsters, the pool fills to its alive
// limit and, over time, every point is used.
func TestOnePerPointHoldsAcrossChurn(t *testing.T) {
	p := latticePool()
	s := newSpawner(t, p)
	ents := entity.NewTable()
	used := map[string]bool{}
	check := func(at num.Millis) []*entity.Entity {
		ms := poolMonsters(ents, "pool_a")
		for id, n := range occupancy(p, ms) {
			if id == "" {
				t.Fatalf("at %d: %d monsters spawned outside every point", at, n)
			}
			if n > 1 {
				t.Fatalf("at %d: point %s holds %d living monsters", at, id, n)
			}
			used[id] = true
		}
		return ms
	}
	at := num.Millis(0)
	for ; at < 1000; at += 50 {
		s.Step(at, ents)
		check(at)
	}
	if n := len(poolMonsters(ents, "pool_a")); n != 12 {
		t.Fatalf("%d of 12 alive after the first second on 18 points", n)
	}
	for step := 0; at < 605_000; at, step = at+50, step+1 {
		s.Step(at, ents)
		if ms := check(at); step%20 == 0 && len(ms) > 0 {
			ms[step%len(ms)].Alive = false
		}
	}
	if len(used) != len(p.Circles) {
		t.Fatalf("only %d of %d points were ever used", len(used), len(p.Circles))
	}
}

// A point stays taken while its monster lives, wherever the monster has
// wandered (chasing a player): the replacement of another monster goes to
// the freed point, never to the point of the one that walked away.
func TestOnePerPointHeldWhileMonsterWanders(t *testing.T) {
	for seed := range uint64(20) {
		p := testPool()
		p.AliveLimit, p.OnePerPoint = 2, true
		p.Circles = []mapdata.Circle{
			{ID: "pt_w", Center: geom.Pt{X: 60_000, Y: 10_000}, RadiusMM: 1000, Enabled: true},
			{ID: "pt_e", Center: geom.Pt{X: 70_000, Y: 10_000}, RadiusMM: 1000, Enabled: true},
		}
		s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: templates, Space: field{}, Builder: builder{}, Placement: testPlacement, Seed: seed})
		if err != nil {
			t.Fatal(err)
		}
		ents := entity.NewTable()
		s.Step(0, ents)
		ms := poolMonsters(ents, "pool_a")
		if len(ms) != 2 {
			t.Fatalf("seed %d: %d of 2 alive", seed, len(ms))
		}
		wander, die := ms[0], ms[1]
		wander.Move.Place(geom.Pt{X: 90_000, Y: 40_000})
		freed := occupancyPoint(p, die.Home.Pos)
		die.Alive = false
		for at := num.Millis(50); at < 20_000; at += 50 {
			s.Step(at, ents)
		}
		ms = poolMonsters(ents, "pool_a")
		if len(ms) != 2 {
			t.Fatalf("seed %d: %d of 2 alive after the respawn window", seed, len(ms))
		}
		for _, m := range ms {
			if m.ID != wander.ID && occupancyPoint(p, m.Home.Pos) != freed {
				t.Fatalf("seed %d: replacement spawned on %s, the freed point is %s", seed, occupancyPoint(p, m.Home.Pos), freed)
			}
		}
	}
}

func occupancyPoint(p spawn.Pool, at geom.Pt) string {
	for _, c := range p.Circles {
		if geom.InCircle(c.Center, c.RadiusMM, at) {
			return c.ID
		}
	}
	return ""
}

// With one monster per point, a pool whose alive limit exceeds its points
// could never fill: the configuration is refused.
func TestOnePerPointNeedsEnoughPoints(t *testing.T) {
	p := latticePool()
	p.AliveLimit = len(p.Circles) + 1
	_, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: templates, Space: field{}, Builder: builder{}, Placement: testPlacement})
	if !errors.Is(err, spawn.ErrConfig) {
		t.Fatalf("alive limit %d on %d points: %v", p.AliveLimit, len(p.Circles), err)
	}
}
