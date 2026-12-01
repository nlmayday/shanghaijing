package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// The scene counts its players and monsters for the loop metrics
// (DEC-2026-142④): a dead player still in the table counts, a dummy is
// neither.
func TestPopulationCountsPlayersAndMonsters(t *testing.T) {
	sc := newScene(t, flat{}, scene.Config{})
	add := func(e entity.Entity) {
		t.Helper()
		if _, err := sc.Entities().Add(e); err != nil {
			t.Fatal(err)
		}
	}
	add(entity.Entity{Kind: entity.Player, Character: 1, Alive: true})
	add(entity.Entity{Kind: entity.Player, Character: 2, Alive: false})
	add(entity.Entity{Kind: entity.Monster, Alive: true})
	add(entity.Entity{Kind: entity.Monster, Alive: true})
	add(entity.Entity{Kind: entity.Monster, Alive: true})
	add(entity.Entity{Kind: entity.Dummy, Alive: true})
	if p, m := sc.Population(); p != 2 || m != 3 {
		t.Fatalf("population %d players %d monsters, want 2 and 3", p, m)
	}
}
