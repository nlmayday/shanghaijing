// Package observe is the configuration of the hold-to-observe interactions
// (P2-A21; 03_content/08 §2 SQ105 对残像或野外 M106 使用观察交互并坚持 15 秒;
// 03_content/11 §2 SQ105 M01 坚持观察，别攻击; 02_requirements/14 §5 交互、机制).
// A configured observation (quest/observations) names the monster templates
// that may be observed (a personal unit's template, a wild monster's), how
// long the hold lasts, how far the observer may stand, and the mechanic
// event a completed hold is (counted by a MECHANIC objective). The scene
// runs the hold as a channel (scene/observe.go). No code branches on an
// observation, quest or template ID.
package observe

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/personal"
)

// Table is the configuration table of the observations.
const Table = "quest/observations"

// ErrConfig: an observation row the runtime cannot use.
var ErrConfig = errors.New("observe: invalid configuration")

// Def is one configured observation.
type Def struct {
	ID string
	// Mechanic is the mechanic event a completed hold hands out.
	Mechanic string
	// Monsters are the templates that may be observed.
	Monsters []string
	// Duration is the hold's length; Range the farthest the observer may
	// stand from the target (inclusive).
	Duration num.Millis
	Range    num.Millimetres
}

// Set is the observations, with each template's rows in row order.
type Set struct {
	defs       []Def
	byTemplate map[string][]int
}

// SetFrom parses the observation rows (active rows: the caller filters).
func SetFrom(rows []map[string]any) (*Set, error) {
	s := &Set{byTemplate: map[string][]int{}}
	ids, mechanics := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		d, err := defFrom(r)
		if err != nil {
			return nil, err
		}
		switch {
		case ids[d.ID]:
			return nil, fmt.Errorf("%w: observation %s configured twice", ErrConfig, d.ID)
		case mechanics[d.Mechanic]:
			return nil, fmt.Errorf("%w: observation %s shares mechanic_event_id %s", ErrConfig, d.ID, d.Mechanic)
		}
		ids[d.ID], mechanics[d.Mechanic] = true, true
		for _, m := range d.Monsters {
			s.byTemplate[m] = append(s.byTemplate[m], len(s.defs))
		}
		s.defs = append(s.defs, d)
	}
	return s, nil
}

func defFrom(r map[string]any) (Def, error) {
	d := Def{ID: str(r, "observation_id"), Mechanic: str(r, "mechanic_event_id"), Duration: millis(r["duration_ms"]),
		Range: personal.Metres(r["range_m"])}
	if d.ID == "" {
		d.ID = str(r, "id")
	}
	list, _ := r["monster_ids"].([]any)
	for _, v := range list {
		if m, ok := v.(string); ok && m != "" {
			d.Monsters = append(d.Monsters, m)
		}
	}
	slices.Sort(d.Monsters)
	switch {
	case d.ID == "" || d.Mechanic == "" || len(d.Monsters) == 0 || len(d.Monsters) != len(list):
		return Def{}, fmt.Errorf("%w: observation %q needs observation_id, mechanic_event_id and monster_ids", ErrConfig, d.ID)
	case len(slices.Compact(slices.Clone(d.Monsters))) != len(d.Monsters):
		return Def{}, fmt.Errorf("%w: observation %s lists a monster twice", ErrConfig, d.ID)
	case d.Duration <= 0 || d.Range <= 0:
		return Def{}, fmt.Errorf("%w: observation %s needs duration_ms > 0 and range_m > 0 (%d ms, %d mm)", ErrConfig, d.ID,
			d.Duration, d.Range)
	}
	return d, nil
}

// For is the first observation of template whose mechanic event waiting
// reports an objective waits for.
func (s *Set) For(template string, waiting func(mechanic string) bool) (Def, bool) {
	if s == nil {
		return Def{}, false
	}
	for _, i := range s.byTemplate[template] {
		if waiting(s.defs[i].Mechanic) {
			return s.defs[i], true
		}
	}
	return Def{}, false
}

// Monsters is every template some observation lists, sorted.
func (s *Set) Monsters() []string {
	if s == nil {
		return nil
	}
	out := make([]string, 0, len(s.byTemplate))
	for m := range s.byTemplate {
		out = append(out, m)
	}
	slices.Sort(out)
	return out
}

// Defs is the observations in row order.
func (s *Set) Defs() []Def {
	if s == nil {
		return nil
	}
	return slices.Clone(s.defs)
}

func str(r map[string]any, k string) string {
	v, _ := r[k].(string)
	return v
}

// millis reads a millisecond column (YAML gives int64; hand-built rows
// int); 0 when unreadable (the caller refuses it).
func millis(v any) num.Millis {
	switch x := v.(type) {
	case int:
		return num.Millis(x)
	case int64:
		return num.Millis(x)
	}
	return 0
}
