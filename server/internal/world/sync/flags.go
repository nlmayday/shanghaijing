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
	return out
}
