package combat

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ErrTriggerCycle is returned when a trigger chain can reach itself (§8.1).
var ErrTriggerCycle = errors.New("combat: trigger chain can reach itself")

// Trigger event kinds (06_data/04 §5.8 effects.trigger.event).
const (
	TriggerOnHit     = "HIT"
	TriggerOnCrit    = "CRIT"
	TriggerOnTakeHit = "TAKE_HIT"
	TriggerOnKill    = "KILL"
	// TriggerOnHeal is the post-heal timing (P2-F03b): the holder's instant
	// heal resolved.
	TriggerOnHeal = "HEAL"
)

// Drop reasons of DroppedTrigger.
const DropRateCap = "RATE_CAP"

// TriggerParams are the §8.1 limits.
type TriggerParams struct {
	MaxDepth      int        // derived depth limit: depth-MaxDepth events trigger nothing
	DefaultICD    num.Millis // trigger ICD when none is declared
	MinICD        num.Millis // declared ICDs may not be lower
	RatePerWindow int        // derived resolutions per character per window
	RateWindow    num.Millis
}

func (t TriggerParams) validate() error {
	if t.MaxDepth < 1 || t.MinICD <= 0 || t.DefaultICD < t.MinICD || t.RatePerWindow < 1 || t.RateWindow <= 0 {
		return fmt.Errorf("%w: trigger limits %+v", ErrInvalidParams, t)
	}
	return nil
}

// ValidateTriggers checks declared ICDs against the floor (§8.1).
func ValidateTriggers(p Params, ts []Trigger) error {
	for _, t := range ts {
		if t.ID == "" || t.On == "" || t.EffectID == "" {
			return fmt.Errorf("%w: trigger %q needs an ID, an event and an effect", ErrInvalidParams, t.ID)
		}
		if t.MinInterval != 0 && t.MinInterval < p.Triggers.MinICD {
			return fmt.Errorf("%w: trigger %s ICD %d below %d", ErrInvalidParams, t.ID, t.MinInterval, p.Triggers.MinICD)
		}
	}
	return nil
}

// ValidateTriggerGraph rejects trigger chains that can reach themselves
// (§8.1): an edge runs from trigger A to trigger B when A's effect emits B's
// event kind. Any cycle, including a trigger feeding itself, is an error.
func ValidateTriggerGraph(p Params, ts []Trigger) error {
	if err := ValidateTriggers(p, ts); err != nil {
		return err
	}
	const (
		unseen = iota
		active
		done
	)
	state := make([]int, len(ts))
	var visit func(i int, path []string) error
	visit = func(i int, path []string) error {
		state[i] = active
		path = append(path, ts[i].ID)
		for j, next := range ts {
			if !slices.Contains(ts[i].Emits, next.On) {
				continue
			}
			switch state[j] {
			case active:
				return fmt.Errorf("%w: %s → %s", ErrTriggerCycle, strings.Join(path, " → "), next.ID)
			case unseen:
				if err := visit(j, path); err != nil {
					return err
				}
			}
		}
		state[i] = done
		return nil
	}
	for i := range ts {
		if state[i] == unseen {
			if err := visit(i, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// TriggerEvent is a hit, crit, take-hit or kill that may fire triggers. Root
// events (player-submitted skills and basic attacks) have depth 0; DOT,
// transfer and derived damage never act as roots.
type TriggerEvent struct {
	RootID uint64
	Depth  int
	Kind   string
	Target string
	At     num.Millis
}

// DerivedEvent is one fired trigger; it carries the root event ID and its depth.
type DerivedEvent struct {
	RootID    uint64
	Depth     int
	TriggerID string
	EffectID  string
	Target    string
	At        num.Millis
}

// DroppedTrigger is the log record of a derived resolution dropped by the
// per-character rate cap (not queued, not delayed).
type DroppedTrigger struct {
	RootID    uint64
	TriggerID string
	Target    string
	At        num.Millis
	Reason    string
}

// FireRecord is one past firing kept in TriggerState.
type FireRecord struct {
	TriggerID string
	Target    string
	RootID    uint64
	At        num.Millis
}

// TriggerState is the caller-held trigger history of one character.
type TriggerState struct {
	Fires []FireRecord
}

func (p Params) icd(t Trigger) num.Millis {
	if t.MinInterval == 0 {
		return p.Triggers.DefaultICD
	}
	return t.MinInterval
}

// blocked reports whether t may not fire on ev: once per trigger, target and
// root; across roots the trigger's ICD applies.
func (p Params) blocked(st []FireRecord, t Trigger, ev TriggerEvent) bool {
	for _, f := range st {
		if f.TriggerID != t.ID {
			continue
		}
		if f.RootID == ev.RootID {
			if f.Target == ev.Target {
				return true
			}
			continue
		}
		if ev.At < f.At+p.icd(t) {
			return true
		}
	}
	return false
}

// EvaluateTriggers fires the triggers listening to ev in ID order, applying
// §8.1: events at depth ≥ MaxDepth trigger nothing; each trigger source
// fires once per target per root event; across roots its ICD applies; a
// character resolves at most RatePerWindow derived events per window, the
// excess is dropped and logged. The input state is not modified.
func EvaluateTriggers(p Params, st TriggerState, ev TriggerEvent, ts []Trigger) ([]DerivedEvent, []DroppedTrigger, TriggerState, error) {
	if ev.Depth >= p.Triggers.MaxDepth {
		return nil, nil, st, nil
	}
	keep := p.Triggers.RateWindow
	for _, t := range ts {
		keep = max(keep, p.icd(t))
	}
	fires := make([]FireRecord, 0, len(st.Fires)+len(ts))
	for _, f := range st.Fires {
		if f.At > ev.At-keep || f.RootID == ev.RootID {
			fires = append(fires, f)
		}
	}
	order := slices.Clone(ts)
	slices.SortFunc(order, func(a, b Trigger) int { return strings.Compare(a.ID, b.ID) })
	var fired []DerivedEvent
	var dropped []DroppedTrigger
	for _, t := range order {
		if t.On != ev.Kind || p.blocked(fires, t, ev) {
			continue
		}
		recent := 0
		for _, f := range fires {
			if f.At > ev.At-p.Triggers.RateWindow {
				recent++
			}
		}
		if recent >= p.Triggers.RatePerWindow {
			dropped = append(dropped, DroppedTrigger{RootID: ev.RootID, TriggerID: t.ID, Target: ev.Target, At: ev.At, Reason: DropRateCap})
			continue
		}
		fires = append(fires, FireRecord{TriggerID: t.ID, Target: ev.Target, RootID: ev.RootID, At: ev.At})
		fired = append(fired, DerivedEvent{RootID: ev.RootID, Depth: ev.Depth + 1, TriggerID: t.ID, EffectID: t.EffectID, Target: ev.Target, At: ev.At})
	}
	return fired, dropped, TriggerState{Fires: fires}, nil
}
