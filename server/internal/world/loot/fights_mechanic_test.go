package loot

import "testing"

// 10 §7 (P2-A10): a mechanic action of the owner on the monster (an
// interrupt of its windup) keeps the ownership like damage, healing and
// tanking; a non-owner's does not, nor one after the release, nor one on
// another monster.
func TestOwnerMechanicActionRefresh(t *testing.T) {
	f := NewFights()
	f.Damaged(7, 100, 0, 30, 0, release)
	f.Damaged(8, 100, 0, 30, 0, release)
	f.Acted(7, 100, 10000, false)
	f.Acted(7, 200, 20000, false) // not the owner
	if got := f.Owner(7, 21999, release); got != owner(100) {
		t.Fatalf("owner after the mechanic action: %+v", got)
	}
	if got := f.Owner(7, 22000, release); got != noOwner {
		t.Fatalf("a non-owner's action refreshed: %+v", got)
	}
	if got := f.Owner(8, release, release); got != noOwner {
		t.Fatalf("an action on monster 7 refreshed monster 8: %+v", got)
	}
	f.Acted(7, 100, 23000, false)
	if got := f.Owner(7, 23000, release); got != noOwner {
		t.Fatalf("an action after the release restored the ownership: %+v", got)
	}
}

// A leash reset forgets the fight: the next effective hit owns anew,
// within what would have been the old owner's window.
func TestLeashResetClearsOwnership(t *testing.T) {
	f := NewFights()
	f.Damaged(7, 100, 0, 30, 0, release)
	f.Forget(7)
	if got := f.Owner(7, 1000, release); got != noOwner {
		t.Fatalf("owner after the reset: %+v", got)
	}
	f.Damaged(7, 200, 0, 30, 2000, release)
	if got := f.Owner(7, 2000, release); got != owner(200) {
		t.Fatalf("owner after the reset and a new hit: %+v", got)
	}
}
