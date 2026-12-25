package loot

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Fights records, per monster, the effective first-hit ownership and what
// each character did in the fight (10 §7; 10 §8 step 1), so a death can
// freeze them into an Engagement. Loop only. Monsters are keyed by their
// runtime entity ID; times are server Unix milliseconds. The release window
// is the monster's loot profile first_hit_release_ms, passed by the caller.
//
// The same record is the boss contribution ledger (P2-A11, 10 §7): each
// participant's damage, healing, tanking and mechanic parts. Recording an
// action of a known participant allocates nothing; a fight whose parts
// changed is listed once in the dirty list for the contribution hints.
type Fights struct {
	m     map[uint64]*fight
	dirty []uint64
	// scratch of the contribution evaluation (contribution.go).
	ids    []int64
	parts  []rloot.Parts
	shares []num.BPS
}

type fight struct {
	owner      int64 // character holding the effective first hit, 0 none
	ownerParty int64
	lastAction int64 // the owner's last qualifying action
	release    int64 // the monster's release window, from the last hit
	dirty      bool
	parts      map[int64]*part
}

// part is one participant's record plus what its last contribution hint
// told it.
type part struct {
	lootplan.Participant
	told         bool
	toldEligible bool
	toldBPS      int64
	toldAt       int64 // server ms of the last hint
}

// NewFights returns an empty recorder.
func NewFights() *Fights { return &Fights{m: map[uint64]*fight{}} }

func (f *Fights) get(monster uint64) *fight {
	x, ok := f.m[monster]
	if !ok {
		x = &fight{parts: map[int64]*part{}}
		f.m[monster] = x
	}
	return x
}

// touch lists a changed fight once in the dirty list.
func (f *Fights) touch(monster uint64, x *fight) {
	if !x.dirty {
		x.dirty = true
		f.dirty = append(f.dirty, monster)
	}
}

// TakeDirty appends the monsters whose fights changed since the last call
// to dst, ascending, and clears the list.
func (f *Fights) TakeDirty(dst []uint64) []uint64 {
	for _, m := range f.dirty {
		if x, ok := f.m[m]; ok && x.dirty {
			x.dirty = false
			dst = append(dst, m)
		}
	}
	f.dirty = f.dirty[:0]
	slices.Sort(dst)
	return dst
}

// held reports whether the ownership still stands at now: the owner acted
// within the release window (10 §7: released after release ms without a
// qualifying action).
func (x *fight) held(now, release int64) bool {
	return x.owner != 0 && now-x.lastAction < release
}

func (x *fight) part(char, party, now int64) *part {
	p, ok := x.parts[char]
	if !ok {
		p = &part{Participant: lootplan.Participant{CharacterID: char, PartyID: party, FirstActionUnixMs: now}}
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
	f.touch(monster, x)
	switch {
	case !x.held(now, release):
		x.owner, x.ownerParty, x.lastAction = char, party, now
	case x.owner == char:
		x.lastAction = now
	}
}

// Tanked records hp effective damage monster dealt to char: the owner's
// tanking keeps the ownership (10 §7). Only characters tank: damage a
// non-player (a summon) took is nobody's (10 §7 对自有召唤物承伤).
func (f *Fights) Tanked(monster uint64, char, hp, now int64) {
	x, ok := f.m[monster]
	if !ok || hp <= 0 || char == 0 {
		return
	}
	x.part(char, 0, now).Tanking += hp
	f.touch(monster, x)
	if x.owner == char && x.held(now, x.release) {
		x.lastAction = now
	}
}

// Healed records hp effective healing char cast on target: it counts in
// every fight target takes part in (10 §7 治疗; overhealing and healing
// someone outside the fight count nothing) and keeps every ownership char
// still holds. A heal after the release brings nothing back.
func (f *Fights) Healed(char, target, hp, now int64) {
	if char == 0 || hp <= 0 {
		return
	}
	for m, x := range f.m {
		if x.owner == char && x.held(now, x.release) {
			x.lastAction = now
		}
		if _, in := x.parts[target]; in && target != 0 {
			x.part(char, 0, now).Healing += hp
			f.touch(m, x)
		}
	}
}

// Acted records a mechanic action of char on monster (an interrupt of its
// windup, P2-A10): the owner's keeps the ownership (10 §7 机制行为); an
// action after the release brings no ownership back.
//
// key marks a key mechanic (10 §7 关键机制; ISS-337②, 总指挥 2026-12-26,
// interim: interrupting a heavy-cast windup with a control): it sets
// char's mechanic mark, which qualifies alone, and counts once in the
// mechanic part; char joins the fight if it had not. Any other interrupt
// only keeps the ownership and refreshes a participant's last action: it
// neither counts nor joins.
func (f *Fights) Acted(monster uint64, char, now int64, key bool) {
	x, ok := f.m[monster]
	if !ok || char == 0 {
		return
	}
	switch _, in := x.parts[char]; {
	case key:
		p := x.part(char, 0, now)
		p.Mechanic++
		p.MechanicMark = true
		f.touch(monster, x)
	case in:
		x.part(char, 0, now)
	}
	if x.owner == char && x.held(now, x.release) {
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
		parts = append(parts, p.Participant)
	}
	slices.SortFunc(parts, func(a, b lootplan.Participant) int { return cmpInt(a.CharacterID, b.CharacterID) })
	return own, parts
}

// Participants appends the characters of monster's fight to dst, ascending.
func (f *Fights) Participants(monster uint64, dst []int64) []int64 {
	if x, ok := f.m[monster]; ok {
		for c := range x.parts {
			dst = append(dst, c)
		}
	}
	slices.Sort(dst)
	return dst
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
