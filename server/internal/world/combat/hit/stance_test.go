package hit_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

const (
	stHostile  = pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE
	stFriendly = pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY
	stNeutral  = pb.GroundAreaStance_GROUND_AREA_STANCE_NEUTRAL
)

// P2-C12 (总指挥 2026-12-26): one rule gives the stance of an entity and of
// a ground area relative to the viewer; life does not change it.
func TestStanceRelativeToViewer(t *testing.T) {
	pl := &entity.Entity{ID: 1, Kind: entity.Player, Alive: true}
	mate := &entity.Entity{ID: 2, Kind: entity.Player, Alive: true}
	mob := &entity.Entity{ID: 3, Kind: entity.Monster, Alive: true}
	npc := &entity.Entity{ID: 4, Kind: entity.NPC, Alive: true}
	deadPl := &entity.Entity{ID: 5, Kind: entity.Player}
	for _, c := range []struct {
		name         string
		viewer, that *entity.Entity
		want         pb.GroundAreaStance
	}{
		{"self", pl, pl, stFriendly},
		{"other player", pl, mate, stFriendly},
		{"monster to player", pl, mob, stHostile},
		{"player to monster", mob, pl, stHostile},
		{"npc", pl, npc, stNeutral},
		{"dead viewer still sees the monster hostile", deadPl, mob, stHostile},
		{"monster sees a dead player hostile", mob, deadPl, stHostile},
	} {
		if got := hit.Stance(c.viewer, c.that); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// The same monster is hostile to a player and friendly to another monster.
	mob2 := &entity.Entity{ID: 6, Kind: entity.Monster, Alive: true}
	if hit.Stance(pl, mob) == hit.Stance(mob2, mob) {
		t.Error("one entity gives every viewer the same stance")
	}
}

func TestAreaStance(t *testing.T) {
	pl := &entity.Entity{ID: 1, Kind: entity.Player, Alive: true}
	mate := &entity.Entity{ID: 2, Kind: entity.Player, Alive: true}
	mob := &entity.Entity{ID: 3, Kind: entity.Monster, Alive: true}
	deadPl := &entity.Entity{ID: 5, Kind: entity.Player}
	for _, c := range []struct {
		name          string
		heal          bool
		owner, viewer *entity.Entity
		want          pb.GroundAreaStance
	}{
		{"own heal", true, pl, pl, stFriendly},
		{"mate's heal", true, pl, mate, stFriendly},
		{"monster heal seen by player", true, mob, pl, stNeutral},
		{"own damage", false, pl, pl, stNeutral},
		{"mate's damage", false, pl, mate, stNeutral},
		{"monster damage seen by player", false, mob, pl, stHostile},
		{"monster damage seen by a dead player", false, mob, deadPl, stHostile},
		{"player damage seen by monster", false, pl, mob, stHostile},
	} {
		if got := hit.AreaStance(c.heal, c.owner, c.viewer); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
