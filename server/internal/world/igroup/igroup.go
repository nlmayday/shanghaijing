// Package igroup is the ordered interaction groups of the quests (P2-A19;
// 03_content/08 §2 SQ102 lamps, SQ107 mirrors; 02_requirements/14 §5
// 交互、机制): a configured, ordered list of interaction markers on one map
// whose in-order completion is one mechanic event (the group's
// mechanic_event_id, counted by a MECHANIC objective). A step out of order
// either resets the steps done (RESET) or is refused with the steps kept
// (REFUSE), as the row says. The steps are a character's own and live in
// the map loop only (the scene keeps one Progress per character and group,
// gone when it leaves the map); only the completion reaches the quest
// book. No code branches on a group or quest ID.
package igroup

import (
	"errors"
	"fmt"
	"slices"
)

// Table is the configuration table of the groups.
const Table = "quest/interact_groups"

// ErrConfig: a group row the runtime cannot use.
var ErrConfig = errors.New("igroup: invalid configuration")

// WrongOrder is what a step out of order does (interact_groups.wrong_order).
type WrongOrder string

// Wrong-order modes.
const (
	// WrongReset clears every step done; nothing else is taken or spawned.
	WrongReset WrongOrder = "RESET"
	// WrongRefuse refuses the step and keeps the steps done.
	WrongRefuse WrongOrder = "REFUSE"
)

// Group is one configured group: its markers in the required order.
type Group struct {
	ID         string
	Map        string
	Markers    []string
	Mechanic   string
	WrongOrder WrongOrder
}

// Progress is a character's steps on one group: Next is the index of the
// marker due (the count done); Complete once the last one was done.
type Progress struct {
	Next     int
	Complete bool
}

// Outcome is what one interaction did to a group.
type Outcome int

// Outcomes of Step.
const (
	// Advanced: the marker due, more remain.
	Advanced Outcome = iota + 1
	// Completed: the last marker due; the group's mechanic event is due.
	Completed
	// Reset: out of order in RESET mode; every step done was cleared.
	Reset
	// Refused: out of order in REFUSE mode; nothing changed.
	Refused
	// Repeat: a marker already done; nothing changed.
	Repeat
	// AlreadyComplete: the group was complete; nothing changed.
	AlreadyComplete
)

// Step is p after an interaction with marker (one of g's): the new
// progress and what happened.
func (g Group) Step(p Progress, marker string) (Progress, Outcome) {
	if p.Complete {
		return p, AlreadyComplete
	}
	i := slices.Index(g.Markers, marker)
	switch {
	case i < 0:
		return p, Refused
	case i < p.Next:
		return p, Repeat
	case i > p.Next && g.WrongOrder == WrongRefuse:
		return p, Refused
	case i > p.Next:
		return Progress{}, Reset
	}
	p.Next++
	if p.Next == len(g.Markers) {
		p.Complete = true
		return p, Completed
	}
	return p, Advanced
}

// Done is the markers p has done, in order.
func (g Group) Done(p Progress) []string {
	return slices.Clone(g.Markers[:min(p.Next, len(g.Markers))])
}

// Set is the groups by map, each marker in at most one group.
type Set struct {
	byMap    map[string][]Group
	byMarker map[[2]string]int // (map, marker) → index in byMap[map]
}

// SetFrom parses the interact_groups rows (active rows: the caller filters).
func SetFrom(rows []map[string]any) (*Set, error) {
	s := &Set{byMap: map[string][]Group{}, byMarker: map[[2]string]int{}}
	mechs := map[string]string{}
	for _, r := range rows {
		g, err := groupFrom(r)
		if err != nil {
			return nil, err
		}
		if other, dup := mechs[g.Mechanic]; dup {
			return nil, fmt.Errorf("%w: groups %s and %s share mechanic_event_id %s", ErrConfig, other, g.ID, g.Mechanic)
		}
		mechs[g.Mechanic] = g.ID
		for _, m := range g.Markers {
			k := [2]string{g.Map, m}
			if i, dup := s.byMarker[k]; dup {
				return nil, fmt.Errorf("%w: marker %s of %s is in groups %s and %s", ErrConfig, m, g.Map,
					s.byMap[g.Map][i].ID, g.ID)
			}
			s.byMarker[k] = len(s.byMap[g.Map])
		}
		s.byMap[g.Map] = append(s.byMap[g.Map], g)
	}
	return s, nil
}

func groupFrom(r map[string]any) (Group, error) {
	g := Group{}
	g.ID, _ = r["group_id"].(string)
	if g.ID == "" {
		g.ID, _ = r["id"].(string)
	}
	g.Map, _ = r["map_id"].(string)
	g.Mechanic, _ = r["mechanic_event_id"].(string)
	w, _ := r["wrong_order"].(string)
	g.WrongOrder = WrongOrder(w)
	list, _ := r["marker_ids"].([]any)
	for _, v := range list {
		m, _ := v.(string)
		if m == "" || slices.Contains(g.Markers, m) {
			return Group{}, fmt.Errorf("%w: group %s marker_ids %v: empty or repeated marker", ErrConfig, g.ID, list)
		}
		g.Markers = append(g.Markers, m)
	}
	switch {
	case g.ID == "" || g.Map == "" || g.Mechanic == "":
		return Group{}, fmt.Errorf("%w: group %q needs group_id, map_id and mechanic_event_id", ErrConfig, g.ID)
	case len(g.Markers) < 2:
		return Group{}, fmt.Errorf("%w: group %s has %d markers, an order needs at least 2", ErrConfig, g.ID, len(g.Markers))
	case g.WrongOrder != WrongReset && g.WrongOrder != WrongRefuse:
		return Group{}, fmt.Errorf("%w: group %s wrong_order %q", ErrConfig, g.ID, w)
	}
	return g, nil
}

// Of is the group of marker on map mapID.
func (s *Set) Of(mapID, marker string) (Group, bool) {
	if s == nil {
		return Group{}, false
	}
	i, ok := s.byMarker[[2]string{mapID, marker}]
	if !ok {
		return Group{}, false
	}
	return s.byMap[mapID][i], true
}

// ForMap is map mapID's groups in row order.
func (s *Set) ForMap(mapID string) []Group {
	if s == nil {
		return nil
	}
	return slices.Clone(s.byMap[mapID])
}
