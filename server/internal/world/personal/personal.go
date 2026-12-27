// Package personal is the configuration of personal quest units (P2-A20;
// 03_content/08 §2 SQ105 任务生成的个人任务单位，无掉落，不占 M106 刷新,
// SQ106 弱化妖卫战; 02_requirements/14 §5 击败行: 个人任务单位按任务目标计).
// A configured unit (quest/personal_units) is a monster template tagged
// quest_personal, a trigger circle on a map (an EVENT marker's centre and a
// radius), a leave radius and the objective event it serves: a character
// whose unfinished objective waits for that event and who stands in the
// circle gets the monster at the centre, for that character alone. The
// scene owns the units on the loop (scene/personal.go). No code branches
// on a unit, quest or template ID.
package personal

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Table is the configuration table of the personal units.
const Table = "quest/personal_units"

// Tag marks a monster template made for personal units only: never in a
// spawn pool, never one of the regional monsters.
const Tag = "quest_personal"

// Objective event kinds a unit may serve (the quest domain's Kind values,
// port.QuestKill and port.QuestMechanic).
const (
	KindKill     = "KILL"
	KindMechanic = "MECHANIC"
)

// ErrConfig: a personal unit row the runtime cannot use.
var ErrConfig = errors.New("personal: invalid configuration")

// Def is one configured personal unit.
type Def struct {
	ID, Map, Monster string
	// Trigger is the EVENT marker whose centre is the circle's centre and
	// the unit's birth point.
	Trigger string
	// TriggerRadius: within it the unit appears; LeaveRadius: its owner
	// farther than this from the centre makes it leave.
	TriggerRadius, LeaveRadius num.Millimetres
	// Kind and Ref are the objective event the unit serves: (KILL, its own
	// template) or (MECHANIC, a mechanic event).
	Kind, Ref string
}

// Set is the personal units by map, in row order.
type Set struct {
	byMap map[string][]Def
}

// SetFrom parses the personal unit rows (active rows: the caller filters).
func SetFrom(rows []map[string]any) (*Set, error) {
	s := &Set{byMap: map[string][]Def{}}
	seen := map[string]bool{}
	for _, r := range rows {
		d, err := defFrom(r)
		if err != nil {
			return nil, err
		}
		if seen[d.ID] {
			return nil, fmt.Errorf("%w: personal unit %s configured twice", ErrConfig, d.ID)
		}
		seen[d.ID] = true
		s.byMap[d.Map] = append(s.byMap[d.Map], d)
	}
	return s, nil
}

func defFrom(r map[string]any) (Def, error) {
	d := Def{ID: str(r, "unit_id"), Map: str(r, "map_id"), Monster: str(r, "monster_id"),
		Trigger: str(r, "trigger_marker_id"), TriggerRadius: metres(r["trigger_radius_m"]),
		LeaveRadius: metres(r["leave_radius_m"]), Kind: str(r, "objective_event_type"), Ref: str(r, "objective_ref")}
	if d.ID == "" {
		d.ID = str(r, "id")
	}
	switch {
	case d.ID == "" || d.Map == "" || d.Monster == "" || d.Trigger == "" || d.Ref == "":
		return Def{}, fmt.Errorf("%w: personal unit %q needs unit_id, map_id, monster_id, trigger_marker_id and objective_ref",
			ErrConfig, d.ID)
	case d.TriggerRadius <= 0 || d.LeaveRadius < d.TriggerRadius:
		return Def{}, fmt.Errorf("%w: personal unit %s needs trigger_radius_m > 0 and leave_radius_m ≥ it (%d, %d mm)",
			ErrConfig, d.ID, d.TriggerRadius, d.LeaveRadius)
	case d.Kind != KindKill && d.Kind != KindMechanic:
		return Def{}, fmt.Errorf("%w: personal unit %s objective_event_type %q is not KILL or MECHANIC", ErrConfig, d.ID, d.Kind)
	case d.Kind == KindKill && d.Ref != d.Monster:
		return Def{}, fmt.Errorf("%w: personal unit %s counts kills of %s, its monster is %s", ErrConfig, d.ID, d.Ref, d.Monster)
	}
	return d, nil
}

// ForMap is map mapID's units in row order.
func (s *Set) ForMap(mapID string) []Def {
	if s == nil {
		return nil
	}
	return slices.Clone(s.byMap[mapID])
}

// Tagged reports a monster_templates row tagged quest_personal.
func Tagged(row map[string]any) bool {
	tags, _ := row["tags"].([]any)
	return slices.Contains(tags, any(Tag))
}

func str(r map[string]any, k string) string {
	s, _ := r[k].(string)
	return s
}

// metres reads a metre column as whole millimetres: an integer, or a
// decimal literal with at most three places (data/README.md §5) read
// without floats; 0 when unreadable (the caller refuses it).
func metres(v any) num.Millimetres {
	switch x := v.(type) {
	case int:
		return num.Millimetres(x) * mmPerMetre
	case int64:
		return num.Millimetres(x) * mmPerMetre
	case float64: // hand-built rows (tests)
		return num.Millimetres(x * mmPerMetre)
	case yamlx.Decimal:
		whole, frac, _ := strings.Cut(string(x), ".")
		if len(frac) > 3 {
			return 0
		}
		mm, err := strconv.ParseInt(whole+frac+strings.Repeat("0", 3-len(frac)), 10, 64)
		if err != nil {
			return 0
		}
		return num.Millimetres(mm)
	}
	return 0
}

const mmPerMetre = 1000
