package sync

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Entity state flag bits (EntityFlag, ISS-179): what EntityAppearance.flags
// and EntityFlagsChanged carry, kept as a bit set on the entity.
const (
	flagReturning uint8 = 1 << iota
	flagInSafeZone
	flagInCombat
	flagEscort
	flagPersonal
)

// FlagBits is e's state flag set; safe says e stands in a safe zone.
func FlagBits(e *entity.Entity, safe bool) uint8 {
	var b uint8
	if e.Returning() {
		b |= flagReturning
	}
	if safe {
		b |= flagInSafeZone
	}
	if InCombat(e) {
		b |= flagInCombat
	}
	if e.Kind == entity.NPC && e.OnlyFor != 0 { // a personal escort copy (P2-A18)
		b |= flagEscort
	}
	if e.Kind == entity.Monster && e.OnlyFor != 0 { // a personal quest unit (P2-A20)
		b |= flagPersonal
	}
	return b
}

// FlagList is the wire list of flag set b, in enum order (nil when empty).
func FlagList(b uint8) []pb.EntityFlag {
	var out []pb.EntityFlag
	if b&flagReturning != 0 {
		out = append(out, pb.EntityFlag_ENTITY_FLAG_RETURNING)
	}
	if b&flagInSafeZone != 0 {
		out = append(out, pb.EntityFlag_ENTITY_FLAG_IN_SAFE_ZONE)
	}
	if b&flagInCombat != 0 {
		out = append(out, pb.EntityFlag_ENTITY_FLAG_IN_COMBAT)
	}
	if b&flagEscort != 0 {
		out = append(out, pb.EntityFlag_ENTITY_FLAG_ESCORT)
	}
	if b&flagPersonal != 0 {
		out = append(out, pb.EntityFlag_ENTITY_FLAG_PERSONAL)
	}
	return out
}

// InCombat reports a living monster the AI has in combat (ENTITY_FLAG_IN_COMBAT,
// P2-S07g): from taking a target (aggro or being hit, before its first hit
// lands) until it gives up and walks home or dies. Players never carry the
// flag (their own combat state is SelfCombatState).
func InCombat(e *entity.Entity) bool {
	return e.Kind == entity.Monster && e.Alive && e.Mob.State == entity.MobChase
}
