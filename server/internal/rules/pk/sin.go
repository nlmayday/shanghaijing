package pk

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Sin change reasons.
const (
	ReasonAttack = "ILLEGAL_ATTACK"
	ReasonKill   = "ILLEGAL_KILL"
	ReasonDecay  = "DECAY"
	ReasonHunt   = "RED_HUNT_TASK"
)

// AttackRecord is one charged attack on a victim.
type AttackRecord struct {
	Victim string
	At     num.Millis
}

// SinState is the caller-held sin state of one character.
type SinState struct {
	Value         int64
	Attacks       []AttackRecord // charged attacks still inside the window
	LastIllegalAt num.Millis
	HasIllegal    bool
	Day           int64 // business day of DecayedToday and HuntsToday
	DecayedToday  int64
	HuntsToday    int
}

// SinChange records one sin change with its reason and before/after values.
type SinChange struct {
	Reason string
	Victim string
	Before int64
	After  int64
	Delta  int64
}

// AttackEvent is an illegal effective attack candidate.
type AttackEvent struct {
	Victim string
	At     num.Millis
	Scene  Scene
	Lawful bool // self defence, red-name target, hunt warrant, duel, formal war
}

// KillEvent is a kill candidate.
type KillEvent struct {
	Victim             string
	At                 num.Millis
	Scene              Scene
	Lawful             bool
	Mutual             bool // the victim dealt illegal damage first in this fight
	AttackerRealmOrder int
	VictimRealmOrder   int
}

func (s SinState) clone() SinState {
	out := s
	out.Attacks = append([]AttackRecord(nil), s.Attacks...)
	return out
}

// charge adds the attack sin once per victim per window (12 §4.2).
func (p Params) charge(st *SinState, victim string, at num.Millis) []SinChange {
	kept := st.Attacks[:0]
	charged := false
	for _, a := range st.Attacks {
		if at-a.At < p.AttackWindow {
			kept = append(kept, a)
			if a.Victim == victim {
				charged = true
			}
		}
	}
	st.Attacks = kept
	st.LastIllegalAt, st.HasIllegal = at, true
	if charged {
		return nil
	}
	st.Attacks = append(st.Attacks, AttackRecord{Victim: victim, At: at})
	before := st.Value
	st.Value += p.AttackPoints
	return []SinChange{{Reason: ReasonAttack, Victim: victim, Before: before, After: st.Value, Delta: p.AttackPoints}}
}

// sinScene reports whether the event can produce sin at all.
func (p Params) sinScene(s Scene, lawful bool) (bool, error) {
	rule, err := p.scene(s)
	if err != nil {
		return false, err
	}
	return rule.Sin && !lawful, nil
}

// Attack applies 12 §4.2 to an attack: an illegal effective attack costs
// AttackPoints once per victim per AttackWindow; lawful attacks and scenes
// without sin cost nothing. The input state is not modified.
func Attack(p Params, st SinState, ev AttackEvent) ([]SinChange, SinState, error) {
	ok, err := p.sinScene(ev.Scene, ev.Lawful)
	if err != nil || !ok {
		return nil, st, err
	}
	out := st.clone()
	return p.charge(&out, ev.Victim, ev.At), out, nil
}

// Kill applies 12 §4.2 to a kill: the attack sin first (unless already
// charged in the window), then KillPoints × (1 + min(cap, step × realm
// gap)), floored. Mutual combat keeps the attack sin and adds no kill sin.
func Kill(p Params, st SinState, ev KillEvent) ([]SinChange, SinState, error) {
	ok, err := p.sinScene(ev.Scene, ev.Lawful)
	if err != nil || !ok {
		return nil, st, err
	}
	out := st.clone()
	cs := p.charge(&out, ev.Victim, ev.At)
	if ev.Mutual {
		return cs, out, nil
	}
	gap := int64(max(ev.AttackerRealmOrder-ev.VictimRealmOrder, 0))
	bonus := min(int64(p.RealmGapCap), int64(p.RealmGapStep)*gap)
	kill, err := num.MulDiv(p.KillPoints, num.BPSScale+bonus, num.BPSScale, num.Floor)
	if err != nil {
		return nil, st, err
	}
	before := out.Value
	out.Value += kill
	return append(cs, SinChange{Reason: ReasonKill, Victim: ev.Victim, Before: before, After: out.Value, Delta: kill}), out, nil
}

// TierOf returns the red-name tier of a sin value (12 §5).
func TierOf(p Params, sin int64) SinTier {
	t := p.Tiers[0]
	for _, x := range p.Tiers {
		if sin >= x.Min {
			t = x
		}
	}
	return t
}

// Confiscation is the field red-name spirit-stone confiscation of 12 §5:
// min(floor(balance × penalty), floor(cap units × r)) with r of the
// character's current major realm. Light red names and below lose nothing.
func Confiscation(p Params, sin, balance int64, realm build.RealmID) (int64, error) {
	r, err := p.realm(realm)
	if err != nil {
		return 0, err
	}
	t := TierOf(p, sin)
	if t.Penalty == 0 || balance <= 0 {
		return 0, nil
	}
	share, err := t.Penalty.Apply(balance, num.Floor)
	if err != nil {
		return 0, err
	}
	limit, err := r.Radicand.Scale(t.CapUnits, num.Floor)
	if err != nil {
		return 0, err
	}
	return min(share, limit), nil
}

// DecayInput is the character's situation at one decay tick.
type DecayInput struct {
	At       num.Millis
	Day      int64 // business day (05:00 switch, platform/clock)
	Online   bool
	SafeZone bool
	InCave   bool
	Gray     bool
}

func (st *SinState) rollDay(day int64) {
	if st.Day != day {
		st.Day, st.DecayedToday, st.HuntsToday = day, 0, 0
	}
}

// DecayTick applies one decay step of 12 §6: Amount when online, outside
// safe zones and caves, not gray and Quiet after the last illegal damage,
// within the business-day cap; never below zero.
func DecayTick(p Params, st SinState, in DecayInput) (SinChange, SinState, error) {
	out := st.clone()
	out.rollDay(in.Day)
	if !in.Online || in.SafeZone || in.InCave || in.Gray || (out.HasIllegal && in.At-out.LastIllegalAt < p.Decay.Quiet) {
		return SinChange{Reason: ReasonDecay, Before: out.Value, After: out.Value}, out, nil
	}
	d := min(p.Decay.Amount, p.Decay.DailyCap-out.DecayedToday, out.Value)
	d = max(d, 0)
	before := out.Value
	out.Value -= d
	out.DecayedToday += d
	return SinChange{Reason: ReasonDecay, Before: before, After: out.Value, Delta: -d}, out, nil
}

// HuntReduction applies a completed red-hunt task (12 §6): HuntAmount, at
// most HuntDaily times per business day; never below zero.
func HuntReduction(p Params, st SinState, day int64) (SinChange, SinState, error) {
	out := st.clone()
	out.rollDay(day)
	if out.HuntsToday >= p.Decay.HuntDaily {
		return SinChange{Reason: ReasonHunt, Before: out.Value, After: out.Value}, out, nil
	}
	d := min(p.Decay.HuntAmount, out.Value)
	before := out.Value
	out.Value -= d
	out.HuntsToday++
	return SinChange{Reason: ReasonHunt, Before: before, After: out.Value, Delta: -d}, out, nil
}
