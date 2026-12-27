package sync_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
)

// P2-A20: a personal quest unit (a monster seen by one player only)
// carries ENTITY_FLAG_PERSONAL; an escort copy keeps ENTITY_FLAG_ESCORT
// and a wild monster carries neither.
func TestPersonalFlag(t *testing.T) {
	unit := &entity.Entity{ID: 3, Kind: entity.Monster, Alive: true, OnlyFor: 1}
	wild := &entity.Entity{ID: 4, Kind: entity.Monster, Alive: true}
	escort := &entity.Entity{ID: 5, Kind: entity.NPC, Alive: true, OnlyFor: 1}
	if got := wsync.FlagList(wsync.FlagBits(unit, false)); !slices.Equal(got, []pb.EntityFlag{pb.EntityFlag_ENTITY_FLAG_PERSONAL}) {
		t.Fatalf("personal unit flags %v", got)
	}
	if got := wsync.FlagList(wsync.FlagBits(wild, false)); len(got) != 0 {
		t.Fatalf("wild monster flags %v", got)
	}
	if got := wsync.FlagList(wsync.FlagBits(escort, false)); !slices.Equal(got, []pb.EntityFlag{pb.EntityFlag_ENTITY_FLAG_ESCORT}) {
		t.Fatalf("escort copy flags %v", got)
	}
}
