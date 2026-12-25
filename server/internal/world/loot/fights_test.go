package loot

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// release is a test fixture value standing in for the profile's
// first_hit_release_ms (data/config gives 12 s, 10 §7).
const release = 12000

func owner(c int64) lootplan.Owner {
	return lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: c}
}

var noOwner = lootplan.Owner{Kind: lootplan.OwnerNone}

// 10 §7: the first effective hit takes ownership; others hitting later do
// not take it while the owner keeps acting.
func TestFirstEffectiveHitOwns(t *testing.T) {
	f := NewFights()
	f.Damaged(7, 100, 0, 30, 1000, release)
	f.Damaged(7, 200, 0, 50, 2000, release)
	f.Damaged(7, 100, 0, 30, 11000, release)
	if got := f.Owner(7, 12000, release); got != owner(100) {
		t.Fatalf("owner = %+v, want 100", got)
	}
}

// A hit without HP damage is not an effective first hit.
func TestZeroDamageTakesNothing(t *testing.T) {
	f := NewFights()
	f.Damaged(7, 100, 0, 0, 1000, release)
	f.Damaged(7, 200, 0, 5, 1500, release)
	if got := f.Owner(7, 2000, release); got != owner(200) {
		t.Fatalf("owner = %+v, want 200", got)
	}
}

// The owner idle for the whole window releases the monster; the next
// effective hit takes it. One millisecond short keeps it.
func TestOwnershipReleasedAfterWindow(t *testing.T) {
	f := NewFights()
	f.Damaged(7, 100, 0, 30, 1000, release)
	f.Damaged(7, 200, 0, 30, 1000+release-1, release)
	if got := f.Owner(7, 1000+release-1, release); got != owner(100) {
		t.Fatalf("before the window: %+v", got)
	}
	if got := f.Owner(7, 1000+release, release); got != noOwner {
		t.Fatalf("after the window: %+v, want released", got)
	}
	f.Damaged(7, 200, 0, 30, 1000+release, release)
	if got := f.Owner(7, 1000+release, release); got != owner(200) {
		t.Fatalf("after release the next hitter owns: %+v", got)
	}
}

// Effective healing and tanking by the owner keep the ownership (10 §7);
// a non-owner's do not.
func TestOwnerHealAndTankRefresh(t *testing.T) {
	f := NewFights()
	f.Damaged(7, 100, 0, 30, 0, release)
	f.Healed(100, 100, 5, 10000)
	f.Tanked(7, 100, 15, 20000)
	f.Healed(200, 100, 5, 31000) // not the owner
	if got := f.Owner(7, 31999, release); got != owner(100) {
		t.Fatalf("owner after heal and tank refresh: %+v", got)
	}
	if got := f.Owner(7, 32000, release); got != noOwner {
		t.Fatalf("a non-owner's heal refreshed: %+v", got)
	}
	// A heal after the release does not bring the ownership back.
	f.Healed(100, 100, 5, 33000)
	if got := f.Owner(7, 33000, release); got != noOwner {
		t.Fatalf("heal after release restored ownership: %+v", got)
	}
}

// The frozen engagement lists every acting character ascending by ID with
// first and last action times and damage and tanking parts.
func TestEngagementSnapshot(t *testing.T) {
	f := NewFights()
	f.Damaged(7, 300, 0, 10, 1000, release)
	f.Damaged(7, 100, 0, 20, 2000, release)
	f.Tanked(7, 100, 40, 2500)
	f.Damaged(7, 300, 0, 5, 3000, release)
	f.Damaged(8, 900, 0, 5, 3000, release) // another monster
	own, parts := f.Freeze(7, 4000, release)
	if own != owner(300) {
		t.Fatalf("owner = %+v", own)
	}
	want := []lootplan.Participant{
		{CharacterID: 100, FirstActionUnixMs: 2000, LastActionUnixMs: 2500, Damage: 20, Tanking: 40},
		{CharacterID: 300, FirstActionUnixMs: 1000, LastActionUnixMs: 3000, Damage: 15},
	}
	if len(parts) != len(want) {
		t.Fatalf("participants = %+v", parts)
	}
	for i := range want {
		if parts[i] != want[i] {
			t.Errorf("participant %d = %+v, want %+v", i, parts[i], want[i])
		}
	}
	f.Forget(7)
	if own, parts := f.Freeze(7, 4000, release); own != noOwner || len(parts) != 0 {
		t.Fatalf("forgotten fight still has %+v %+v", own, parts)
	}
}
