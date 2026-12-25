package loot

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// Fights records, per monster, the effective first-hit ownership and what
// each character did in the fight (10 §7; 10 §8 step 1), so a death can
// freeze them into an Engagement. Loop only. Monsters are keyed by their
// runtime entity ID; times are server Unix milliseconds. The release window
// is the monster's loot profile first_hit_release_ms, passed by the caller.
type Fights struct {
	m map[uint64]*fight
}

type fight struct {
	owner      int64 // character holding the effective first hit, 0 none
	ownerParty int64
	lastAction int64 // the owner's last qualifying action
	release    int64 // the monster's release window, from the last hit
	parts      map[int64]*lootplan.Participant
}

// NewFights returns an empty recorder.
func NewFights() *Fights { return &Fights{m: map[uint64]*fight{}} }

func (f *Fights) get(monster uint64) *fight {
	x, ok := f.m[monster]
	if !ok {
		x = &fight{parts: map[int64]*lootplan.Participant{}}
		f.m[monster] = x
	}
	return x
}

// held reports whether the ownership still stands at now: the owner acted
// within the release window (10 §7: released after release ms without a
// qualifying action).
func (x *fight) held(now, release int64) bool {
	return x.owner != 0 && now-x.lastAction < release
}

func (x *fight) part(char, party, now int64) *lootplan.Participant {
	p, ok := x.parts[char]
	if !ok {
		p = &lootplan.Participant{CharacterID: char, PartyID: party, FirstActionUnixMs: now}
		x.parts[char] = p
	}
	p.LastActionUnixMs = now
	return p
}

// Damaged records hp effective HP damage by char on monster. The first
// effective hit on an unowned (or released) monster takes the ownership;
// the owner's hits keep it.
func (f *Fights) Damaged(monster uint64, char, party, hp, now, release int64) {
	if hp <= 0 || char == 0 {
		return
	}
	x := f.get(monster)
	x.release = release
	x.part(char, party, now).Damage += hp
	switch {
	case !x.held(now, release):
		x.owner, x.ownerParty, x.lastAction = char, party, now
	case x.owner == char:
		x.lastAction = now
	}
}

// Tanked records hp effective damage monster dealt to char: the owner's
// tanking keeps the ownership (10 §7).
func (f *Fights) Tanked(monster uint64, char, hp, now int64) {
	x, ok := f.m[monster]
	if !ok || hp <= 0 || char == 0 {
		return
	}
	x.part(char, 0, now).Tanking += hp
	if x.owner == char && x.held(now, x.release) {
		x.lastAction = now
	}
}

// Healed records an effective heal cast by char: every ownership char still
// holds is kept (10 §7). A heal after the release brings nothing back.
func (f *Fights) Healed(char, now int64) {
	for _, x := range f.m {
		if x.owner == char && x.held(now, x.release) {
			x.lastAction = now
		}
	}
}

// Acted records a mechanic action of char on monster (an interrupt of its
// windup, P2-A10): the owner's keeps the ownership (10 §7 机制行为). An
// action after the release brings nothing back.
func (f *Fights) Acted(monster uint64, char, now int64) {
	x, ok := f.m[monster]
	if ok && char != 0 && x.owner == char && x.held(now, x.release) {
		x.part(char, 0, now)
		x.lastAction = now
	}
}

// Owner is the effective first-hit owner of monster at now.
func (f *Fights) Owner(monster uint64, now, release int64) lootplan.Owner {
	x, ok := f.m[monster]
	if !ok || !x.held(now, release) {
		return lootplan.Owner{Kind: lootplan.OwnerNone}
	}
	if x.ownerParty != 0 {
		return lootplan.Owner{Kind: lootplan.OwnerParty, PartyID: x.ownerParty}
	}
	return lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: x.owner}
}

// Freeze returns the owner at now and the participants ascending by
// character ID (10 §8 step 1).
func (f *Fights) Freeze(monster uint64, now, release int64) (lootplan.Owner, []lootplan.Participant) {
	own := f.Owner(monster, now, release)
	x, ok := f.m[monster]
	if !ok {
		return own, nil
	}
	parts := make([]lootplan.Participant, 0, len(x.parts))
	for _, p := range x.parts {
		parts = append(parts, *p)
	}
	slices.SortFunc(parts, func(a, b lootplan.Participant) int { return cmpInt(a.CharacterID, b.CharacterID) })
	return own, parts
}

// Forget drops a monster's fight (it died, or left combat and went home).
func (f *Fights) Forget(monster uint64) { delete(f.m, monster) }

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
