package gmgrant

import (
	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// autoSlot marks a piece without a requested slot.
const autoSlot = -1

// piece is one instance the grant creates: a stack pile or an equipment
// instance, with the slot asked for (autoSlot when none).
type piece struct {
	kind     instance.Kind
	template string
	amount   int64
	bound    bool
	slot     int
	eq       *instance.Equipment
}

// stackPiles splits amount of a template into piles of at most limit, the
// first one at slot (15 §6.1: one pile per slot). More piles than maxPiles
// is BAG_FULL before any pile is built, so a huge amount allocates nothing.
func stackPiles(template string, amount, limit int64, bound bool, slot, maxPiles int) ([]piece, pb.ErrorCode) {
	if amount <= 0 || limit <= 0 {
		return nil, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	}
	n := amount / limit
	if amount%limit != 0 {
		n++
	}
	if n > int64(maxPiles) {
		return nil, pb.ErrorCode_ERROR_CODE_BAG_FULL
	}
	out := make([]piece, 0, n)
	for left := amount; left > 0; left -= limit {
		p := piece{kind: instance.KindStack, template: template, amount: min(left, limit), bound: bound, slot: autoSlot}
		if len(out) == 0 {
			p.slot = slot
		}
		out = append(out, p)
	}
	return out, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// assignSlots gives every piece a slot of a bag of capacity slots whose
// occupied slots are taken: requested slots first (inside the capacity, free
// and not asked twice, else BAG_SLOT_INVALID), then the remaining pieces in
// order on the lowest free slots. Not enough free slots for all pieces is
// BAG_FULL: the whole grant is refused.
func assignSlots(pieces []piece, capacity int, occupied map[int]bool) ([]int, pb.ErrorCode) {
	taken := make(map[int]bool, len(occupied)+len(pieces))
	for s, on := range occupied {
		taken[s] = on
	}
	out := make([]int, len(pieces))
	for i, p := range pieces {
		out[i] = p.slot
		if p.slot == autoSlot {
			continue
		}
		if p.slot < 0 || p.slot >= capacity || taken[p.slot] {
			return nil, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID
		}
		taken[p.slot] = true
	}
	next := 0
	for i := range out {
		if out[i] != autoSlot {
			continue
		}
		for next < capacity && taken[next] {
			next++
		}
		if next >= capacity {
			return nil, pb.ErrorCode_ERROR_CODE_BAG_FULL
		}
		out[i], taken[next] = next, true
	}
	return out, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}
