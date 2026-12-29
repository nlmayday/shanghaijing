package cast

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// TriggerSource is one registered derived trigger source (02_requirements/05
// §8.1; P2-A05): an effects row whose handler the kernel calls at the hit
// timings. Event is the timing it listens to (HIT, CRIT, TAKE_HIT, KILL;
// empty: every timing), Condition its condition code, Interval the
// interval between its fires across root events: the declared icd_ms, or
// trigger.default_icd_ms when the row declares none (Declared false).
// Self and Counting are the row's trigger.acts_on SELF and
// trigger.counting (ISS-379, ISS-380).
type TriggerSource struct {
	Effect, Event, Condition string
	Interval                 num.Millis
	Declared                 bool
	Self, Counting           bool
}

// registerTriggers resolves every row's trigger interval and builds the
// trigger source table: each row with a trigger event or a handler. A
// declared interval below trigger.min_icd_ms refuses the book.
func registerTriggers(effects map[string]*EffectDef, p combat.TriggerParams) ([]TriggerSource, error) {
	var out []TriggerSource
	for _, id := range sortedIDs(effects) {
		d := effects[id]
		tr := &d.Trigger
		if tr.Event == "" && d.Handler == "" {
			continue
		}
		if tr.ICD > 0 && tr.ICD < p.MinICD {
			return nil, fmt.Errorf("cast: book: effect %s trigger icd_ms %d below trigger.min_icd_ms %d", id, tr.ICD, p.MinICD)
		}
		tr.Interval = tr.ICD
		if tr.ICD == 0 {
			tr.Interval = p.DefaultICD
		}
		out = append(out, TriggerSource{Effect: id, Event: tr.Event, Condition: tr.Condition, Interval: tr.Interval, Declared: tr.ICD > 0,
			Self: tr.Self, Counting: tr.Counting})
	}
	return out, nil
}

func sortedIDs(effects map[string]*EffectDef) []string {
	ids := make([]string, 0, len(effects))
	for id := range effects {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// TriggerSources is the trigger source table, by effect ID.
func (b *Book) TriggerSources() []TriggerSource { return slices.Clone(b.triggers) }

// TriggerSource returns the registered trigger source of effects row id.
func (b *Book) TriggerSource(id string) (TriggerSource, bool) {
	i, ok := slices.BinarySearchFunc(b.triggers, id, func(s TriggerSource, id string) int { return strings.Compare(s.Effect, id) })
	if !ok {
		return TriggerSource{}, false
	}
	return b.triggers[i], true
}
