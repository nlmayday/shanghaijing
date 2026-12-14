package shop

import (
	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// placement is where a purchase lands in the bag: merged whole into one
// existing stack (into), or new stacks in the lowest free slots.
type placement struct {
	into    *instance.Item
	slots   []int
	amounts []int64
}

// takes reports whether a live bag stack can take the offer's pieces:
// same template, binding and bound owner, STORE source, not locked, no
// expiry (15 §6.1: 同模板、同绑定、同来源类别才合并).
func takes(o bind.ShopOffer, character int64, it instance.Item) bool {
	binding, owner := instance.Unbound, int64(0)
	if o.Bound {
		binding, owner = instance.BoundToCharacter, character
	}
	return it.Kind == instance.KindStack && !it.Place.Location.Terminal() && it.TemplateID == o.TemplateID &&
		it.Binding == binding && it.BoundOwnerID == owner && it.Source.Class == storeSource && !it.Locked &&
		it.ExpiresAt.IsZero()
}

// mergeRoom is the most pieces one existing stack can still take.
func mergeRoom(o bind.ShopOffer, character int64, items []instance.Item) int64 {
	best := int64(0)
	for _, it := range items {
		if takes(o, character, it) {
			best = max(best, o.StackLimit-it.Amount)
		}
	}
	return best
}

func freeSlots(capacity int, items []instance.Item) []int {
	taken := make(map[int]bool, len(items))
	for _, it := range items {
		taken[it.Place.Slot] = true
	}
	var out []int
	for s := 0; s < capacity; s++ {
		if !taken[s] {
			out = append(out, s)
		}
	}
	return out
}

// bagRoom is the most pieces a purchase can deliver: into one stack, or
// into the free slots.
func bagRoom(o bind.ShopOffer, character int64, capacity int, items []instance.Item) int64 {
	return max(mergeRoom(o, character, items), int64(len(freeSlots(capacity, items)))*o.StackLimit)
}

// plan places quantity pieces: merged into the first stack by slot that
// takes them all, else split by the stack limit into the lowest free
// slots; false when neither fits (BAG_FULL).
func plan(o bind.ShopOffer, character int64, capacity int, items []instance.Item, quantity int64) (placement, bool) {
	for i := range items {
		if takes(o, character, items[i]) && items[i].Amount+quantity <= o.StackLimit {
			return placement{into: &items[i]}, true
		}
	}
	free := freeSlots(capacity, items)
	var p placement
	for left := quantity; left > 0; left -= o.StackLimit {
		if len(p.slots) == len(free) {
			return placement{}, false
		}
		p.slots = append(p.slots, free[len(p.slots)])
		p.amounts = append(p.amounts, min(left, o.StackLimit))
	}
	return p, true
}
