package entity_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// Players, monsters and dummies share one table; IDs increase and are not
// reused, iteration stays in ID order across removals, and one character
// is in a map at most once.
func TestTableSharedByAllKinds(t *testing.T) {
	tab := entity.NewTable()
	p, err := tab.Add(entity.Entity{Kind: entity.Player, Character: 7, Alive: true})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := tab.Add(entity.Entity{Kind: entity.Monster, Template: "wolf", Alive: true})
	d, _ := tab.Add(entity.Entity{Kind: entity.Dummy, Template: "dummy", Alive: true})
	if p.ID != 1 || m.ID != 2 || d.ID != 3 || tab.Len() != 3 {
		t.Fatalf("ids %d %d %d len %d", p.ID, m.ID, d.ID, tab.Len())
	}
	if _, err := tab.Add(entity.Entity{Kind: entity.Player, Character: 7}); err == nil {
		t.Fatal("same character twice")
	}
	if _, err := tab.Add(entity.Entity{Kind: entity.Player}); err == nil {
		t.Fatal("player without character")
	}
	if got, ok := tab.ByCharacter(7); !ok || got != p {
		t.Fatal("by character")
	}
	if !tab.Remove(m.ID) || tab.Remove(m.ID) {
		t.Fatal("remove")
	}
	x, _ := tab.Add(entity.Entity{Kind: entity.Monster, Alive: true})
	if x.ID != 4 {
		t.Fatalf("reused id %d", x.ID)
	}
	var ids []entity.ID
	for _, e := range tab.All() {
		ids = append(ids, e.ID)
	}
	if len(ids) != 3 || ids[0] != 1 || ids[1] != 3 || ids[2] != 4 {
		t.Fatalf("order %v", ids)
	}
	if got, ok := tab.Get(3); !ok || got != d {
		t.Fatal("get")
	}
	tab.Remove(p.ID)
	if _, ok := tab.ByCharacter(7); ok {
		t.Fatal("removed player still routed")
	}
}

// The movement lock follows life and action state; the speed is read from
// the attribute snapshot.
func TestLockAndSpeed(t *testing.T) {
	e := entity.Entity{Kind: entity.Monster, Alive: true, Move: move.NewMover(geom.Pt{}, 0, 0)}
	i, _ := attr.StatMoveSpeed.Index()
	e.Stats.Values[i] = 4200
	if e.Speed() != 4200 {
		t.Fatalf("speed %d", e.Speed())
	}
	for _, c := range []struct {
		alive  bool
		action entity.Action
		want   move.Lock
	}{
		{true, entity.ActionFree, move.Free},
		{true, entity.ActionCasting, move.Casting},
		{true, entity.ActionLocked, move.Locked},
		{false, entity.ActionCasting, move.Dead},
	} {
		e.Alive, e.Action = c.alive, c.action
		if got := e.Lock(); got != c.want {
			t.Errorf("alive %v action %d: lock %d, want %d", c.alive, c.action, got, c.want)
		}
	}
}
