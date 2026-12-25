package scene

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// ISS-328③ (总指挥 2026-12-25): a heal area's allies follow the same target
// relation as attacks. Itself always; a monster only monsters; a player only
// the players it cannot currently attack (the reverse rule until P4's
// relation matrix lands in hit.Hostile): a player hostile to the caster,
// e.g. under attack mode or a red-name hunt, is never healed.
func TestHealAreaAlliesFollowHostility(t *testing.T) {
	caster := &entity.Entity{ID: 1, Kind: entity.Player, Alive: true}
	mate := &entity.Entity{ID: 2, Kind: entity.Player, Alive: true}
	foe := &entity.Entity{ID: 3, Kind: entity.Player, Alive: true}
	mob := &entity.Entity{ID: 4, Kind: entity.Monster, Alive: true}
	mob2 := &entity.Entity{ID: 5, Kind: entity.Monster, Alive: true}
	hostile := func(a, b *entity.Entity) bool { // attack mode on against foe
		return (a.ID == 1 && b.ID == 3) || (a.Kind != b.Kind)
	}
	for _, tc := range []struct {
		name string
		a, b *entity.Entity
		want bool
	}{
		{"self", caster, caster, true},
		{"player the caster cannot attack", caster, mate, true},
		{"player hostile to the caster", caster, foe, false},
		{"monster for a player", caster, mob, false},
		{"monster for a monster", mob, mob2, true},
		{"player for a monster", mob, caster, false},
	} {
		if got := friendlyBy(hostile, tc.a, tc.b); got != tc.want {
			t.Errorf("%s: friendly %v, want %v", tc.name, got, tc.want)
		}
	}
}
