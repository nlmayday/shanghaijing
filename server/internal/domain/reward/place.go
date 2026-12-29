package reward

import (
	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

// piece is one thing a reward delivers into a container: a stack of a
// template (amount pieces) or one equipment instance.
type piece struct {
	template  string
	amount    int64
	limit     int64 // stack limit; 1 for equipment
	equipment bool
	container string
	source    string // source class of the instances
	nameKey   string
	icon      string
	eq        *instance.Equipment // generation input of a new equipment piece
	item      *instance.Item      // the stash instance a claim moves; nil for new pieces
}

// landing is where a piece lands in a container: merged whole into one
// live stack (into), or new instances in free slots (slots, amounts).
type landing struct {
	into    *instance.Item
	slots   []int
	amounts []int64
}

// shelf is a container as a reward sees it while planning: its live
// items and free slots, updated as pieces are planned into it.
type shelf struct {
	id       int64
	kind     string
	capacity int
	items    []instance.Item
	taken    map[int]bool
}

func newShelf(id int64, kind string, capacity int, items []instance.Item) *shelf {
	s := &shelf{id: id, kind: kind, capacity: capacity, items: items, taken: map[int]bool{}}
	for _, it := range items {
		s.taken[it.Place.Slot] = true
	}
	return s
}

// takes reports whether a live stack can take a reward's pieces: same
// template, bound to the character, same source class, not locked, no
// expiry (15 §6.1: 同模板、同绑定、同来源类别才合并). A stash instance being
// claimed keeps its own binding and expiry (a refund stashed with the
// original's, 总指挥 2026-12-30): it merges only into a stack with the same.
func takes(p piece, character int64, it instance.Item) bool {
	if it.Kind != instance.KindStack || it.Place.Location.Terminal() || it.TemplateID != p.template ||
		it.Source.Class != p.source || it.Locked {
		return false
	}
	if p.item == nil {
		return it.Binding == instance.BoundToCharacter && it.BoundOwnerID == character && it.ExpiresAt.IsZero()
	}
	return it.Binding == p.item.Binding && it.BoundOwnerID == p.item.BoundOwnerID && it.ExpiresAt.Equal(p.item.ExpiresAt)
}

// place plans one piece: merged whole into the first stack by slot that
// takes it, else split by the stack limit into the lowest free slots;
// false when neither fits (the piece goes to the reward stash). A planned
// piece updates the shelf.
func (s *shelf) place(p piece, character int64) (landing, bool) {
	if s == nil {
		return landing{}, false
	}
	if !p.equipment {
		for i := range s.items {
			if takes(p, character, s.items[i]) && s.items[i].Amount+p.amount <= p.limit {
				into := s.items[i]
				s.items[i].Amount += p.amount
				s.items[i].Version++
				return landing{into: &into}, true
			}
		}
	}
	var l landing
	left := p.amount
	for slot := 0; slot < s.capacity && left > 0; slot++ {
		if s.taken[slot] {
			continue
		}
		n := min(left, p.limit)
		l.slots, l.amounts = append(l.slots, slot), append(l.amounts, n)
		left -= n
	}
	if left > 0 {
		return landing{}, false
	}
	for _, slot := range l.slots {
		s.taken[slot] = true
	}
	return l, true
}

func (s *shelf) clone() *shelf {
	if s == nil {
		return nil
	}
	c := &shelf{id: s.id, kind: s.kind, capacity: s.capacity, items: append([]instance.Item(nil), s.items...),
		taken: make(map[int]bool, len(s.taken))}
	for k, v := range s.taken {
		c.taken[k] = v
	}
	return c
}
