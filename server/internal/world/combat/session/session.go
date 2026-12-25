// Package session keeps the player combat state tag (02_requirements/05
// §2.2, DEC-2026-054; P1-A11): dealing damage to or casting a skill on a
// hostile target, taking hostile damage or control, or entering a
// monster's threat table puts a player in combat; with no such event for
// the out-of-combat window (combat_rules.out_of_combat_ms, the longer PVP
// window once a player took part) the player leaves it. Recovery, gear
// changes, line changes and duels query it (In). Map loop only.
package session

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Configuration references of the windows (combat_rules.out_of_combat_ms).
const (
	refPVE = "param:COMBAT-COMBAT-RULES-V1/out_of_combat_ms.pve"
	refPVP = "param:COMBAT-COMBAT-RULES-V1/out_of_combat_ms.pvp"
	// refResend is the resend threshold of the combat state event
	// (P2-S07f; placeholder, ISS-336).
	refResend = "param:COMBAT-COMBAT-RULES-V1/out_of_combat_ms.resend_threshold"
)

// ErrInvalidRules: a window is not positive.
var ErrInvalidRules = errors.New("session: invalid out-of-combat windows")

// Rules are the out-of-combat windows.
type Rules struct {
	PVE num.Millis // no event for this long ends combat
	PVP num.Millis // the same once a player took part in the session
	// Resend is how much later the leave moment must move than the one
	// last told to the player before SelfCombatState is sent again
	// (P2-S07f); 0 resends on every extension.
	Resend num.Millis
}

// RulesFrom reads the windows from configuration.
func RulesFrom(src bind.Source) (Rules, error) {
	res := bind.Resolver{Src: src}
	pve, err := res.Millis(refPVE)
	if err != nil {
		return Rules{}, fmt.Errorf("session: %w", err)
	}
	pvp, err := res.Millis(refPVP)
	if err != nil {
		return Rules{}, fmt.Errorf("session: %w", err)
	}
	resend, err := res.Millis(refResend)
	if err != nil {
		return Rules{}, fmt.Errorf("session: %w", err)
	}
	r := Rules{PVE: num.Millis(pve), PVP: num.Millis(pvp), Resend: num.Millis(resend)}
	return r, r.Validate()
}

// Validate checks both windows are positive and the resend threshold is
// not negative.
func (r Rules) Validate() error {
	if r.PVE <= 0 || r.PVP <= 0 || r.Resend < 0 {
		return fmt.Errorf("%w: pve %d pvp %d resend %d", ErrInvalidRules, r.PVE, r.PVP, r.Resend)
	}
	return nil
}

// window is the out-of-combat window of st.
func (r Rules) window(st *entity.CombatState) num.Millis {
	if st.PVP {
		return r.PVP
	}
	return r.PVE
}

// Engage records a qualifying event at at (withPlayer: the other side is
// a player) and reports whether it started a new session, which then
// takes the ID id.
func (r Rules) Engage(st *entity.CombatState, at num.Millis, withPlayer bool, id uint64) bool {
	started := !st.Active
	if started {
		*st = entity.CombatState{Active: true, Session: id, Since: at}
	}
	st.Last = max(st.Last, at)
	st.PVP = st.PVP || withPlayer
	st.Until = st.Last + r.window(st)
	return started
}

// End is a finished session.
type End struct {
	Session  uint64
	Duration num.Millis // from the first event to the moment combat ended
	PVP      bool
}

// Expire ends st's session when its window has passed at now (the window
// is half open: at Last + window the player is out, as combat.Expired).
func (r Rules) Expire(st *entity.CombatState, now num.Millis) (End, bool) {
	if !st.Active || !combat.Expired(st.Last+r.window(st), now) {
		return End{}, false
	}
	end := st.Last + r.window(st)
	out := End{Session: st.Session, Duration: end - st.Since, PVP: st.PVP}
	*st = entity.CombatState{}
	return out, true
}

// Stop ends st's session at now whatever its window (death, ISS-305②);
// nothing when st is not active.
func (r Rules) Stop(st *entity.CombatState, now num.Millis) (End, bool) {
	if !st.Active {
		return End{}, false
	}
	out := End{Session: st.Session, Duration: now - st.Since, PVP: st.PVP}
	*st = entity.CombatState{}
	return out, true
}

// Due reports whether st's leave moment moved far enough past the one
// last told to the player (st.Told) for SelfCombatState to be sent again.
func (r Rules) Due(st *entity.CombatState) bool {
	return st.Active && st.Until-st.Told >= r.Resend && st.Until != st.Told
}

// In reports whether st is in combat at now.
func (r Rules) In(st *entity.CombatState, now num.Millis) bool {
	return st.Active && !combat.Expired(st.Last+r.window(st), now)
}
