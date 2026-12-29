package instance

import "time"

// Held reports the places an owner keeps an instance in: the character's
// bag (and quest bag), equipped slots and character warehouse, and the
// account warehouse shared by the account's characters (P2-S07i). Ground,
// escrows, pending claims, the guild warehouse and terminal locations are
// outside anyone's holding.
func (l Location) Held() bool {
	switch l {
	case LocBag, LocEquipped, LocCharWarehouse, LocAccountWarehouse:
		return true
	}
	return false
}

// AcquiredAfter returns the acquired time of an instance (or of the pieces
// arriving at a stack) that was at from with acquired time at and is now at
// to, at the op's time now (the executor's platform clock; stored as an
// absolute time, ItemInstanceView.acquired_at_unix_ms). Entering a held
// place from outside the holding (a new instance, ground, escrow, pending
// claim, guild warehouse) or from another character's holding is a new
// acquisition; moves inside the holding and moves out of it keep at.
// Pass Place{} as from for newly produced pieces.
func AcquiredAfter(from Place, at time.Time, to Place, now time.Time) time.Time {
	if !to.Location.Held() {
		return at
	}
	if !from.Location.Held() {
		return now
	}
	if from.OwnerChar != 0 && to.OwnerChar != 0 && from.OwnerChar != to.OwnerChar {
		return now
	}
	return at
}
