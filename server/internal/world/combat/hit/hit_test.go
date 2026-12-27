package hit_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

var fan = combat.Shape{Kind: combat.ShapeSector, Origin: geom.Pt{X: 50_000, Y: 50_000}, Radius: 3500, AngleMdeg: 90_000}

// fanCands: eight candidates inside the fan (two at the same distance)
// and two outside, in an order unrelated to distance or ID.
func fanCands() []hit.Cand {
	at := func(id entity.ID, dx, dy int64) hit.Cand {
		return hit.Cand{ID: id, Pos: geom.Pt{X: 50_000 + dx, Y: 50_000 + dy}}
	}
	return []hit.Cand{
		at(9, 3000, 0), at(4, 1000, 500), at(7, 2500, -800), at(2, 1200, 0), at(12, 1200, 0),
		at(3, 3400, 300), at(5, 800, -700), at(8, 2000, 1500), at(1, -1000, 0), at(6, 3600, 0),
	}
}

// Eight targets in a fan capped at five: the five nearest, nearest first,
// equal distances by entity ID.
func TestSelectCapsByDistanceThenID(t *testing.T) {
	got := hit.Select(fan, 0, fanCands(), 5, nil)
	var ids []entity.ID
	for _, c := range got {
		ids = append(ids, c.ID)
	}
	if want := []entity.ID{5, 4, 2, 12, 8}; !slices.Equal(ids, want) {
		t.Fatalf("hit %v, want %v", ids, want)
	}
	if all := hit.Select(fan, 0, fanCands(), 0, nil); len(all) != 8 {
		t.Errorf("uncapped fan hit %d, want 8", len(all))
	}
	single := combat.Shape{Kind: combat.ShapeSingle, Origin: fan.Origin, Radius: 2200}
	if got := hit.Select(single, 7, fanCands(), 1, nil); len(got) != 0 {
		t.Errorf("single target beyond range hit: %v", got)
	}
	if got := hit.Select(single, 4, fanCands(), 1, nil); len(got) != 1 || got[0].ID != 4 {
		t.Errorf("single target in range: %v", got)
	}
}

// Player against player is never attackable in P1; players and monsters
// attack each other; nobody attacks itself or the dead.
func TestHostile(t *testing.T) {
	p1 := &entity.Entity{ID: 1, Kind: entity.Player, Alive: true}
	p2 := &entity.Entity{ID: 2, Kind: entity.Player, Alive: true}
	m := &entity.Entity{ID: 3, Kind: entity.Monster, Alive: true}
	d := &entity.Entity{ID: 4, Kind: entity.Dummy, Alive: true}
	m2 := &entity.Entity{ID: 5, Kind: entity.Monster, Alive: true}
	dead := &entity.Entity{ID: 6, Kind: entity.Monster}
	for _, c := range []struct {
		a, b *entity.Entity
		want bool
	}{{p1, p2, false}, {p1, m, true}, {p1, d, true}, {m, p1, true}, {m, m2, false}, {p1, p1, false}, {p1, dead, false}} {
		if got := hit.Hostile(c.a, c.b); got != c.want {
			t.Errorf("Hostile(%d, %d) = %v, want %v", c.a.ID, c.b.ID, got, c.want)
		}
	}
}

// P2-A20: a personal quest unit (OnlyFor set) fights its owner only: the
// owner attacks it and it attacks the owner; for anyone else it is no
// enemy either way, and no ally of the other monsters.
func TestPersonalUnitFightsItsOwnerOnly(t *testing.T) {
	owner := &entity.Entity{ID: 1, Kind: entity.Player, Alive: true}
	other := &entity.Entity{ID: 2, Kind: entity.Player, Alive: true}
	unit := &entity.Entity{ID: 3, Kind: entity.Monster, Alive: true, OnlyFor: 1}
	wild := &entity.Entity{ID: 4, Kind: entity.Monster, Alive: true}
	for _, c := range []struct {
		a, b *entity.Entity
		want bool
	}{{owner, unit, true}, {unit, owner, true}, {other, unit, false}, {unit, other, false}, {other, wild, true}} {
		if got := hit.Hostile(c.a, c.b); got != c.want {
			t.Errorf("Hostile(%d, %d) = %v, want %v", c.a.ID, c.b.ID, got, c.want)
		}
	}
	if hit.Friendly(wild, unit) || hit.Friendly(unit, wild) {
		t.Error("a personal unit and a wild monster are allies")
	}
	if !hit.Friendly(unit, unit) {
		t.Error("a personal unit is not its own ally")
	}
}

func BenchmarkHitFan5(b *testing.B) {
	cands := fanCands()
	buf := make([]hit.Cand, 0, len(cands))
	b.ReportAllocs()
	for b.Loop() {
		buf = hit.Select(fan, 0, cands, 5, buf)
	}
	if len(buf) != 5 {
		b.Fatal(len(buf))
	}
}
