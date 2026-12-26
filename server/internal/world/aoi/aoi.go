// Package aoi is a map's area of interest (P1-A06): which entities each
// observer sees, decided only by authoritative server positions
// (02_requirements/09; 04_ux/02 §2: window size never widens it). An
// entity enters an observer's view within world_runtime.aoi_enter_radius_m
// and leaves it beyond world_runtime.aoi_leave_radius_m; the gap between
// the two keeps an entity on the edge from flickering in and out.
//
// Candidates come from a uniform grid whose cells are as wide as the leave
// radius, so the 3×3 cells around an observer hold everyone it can see.
// Every check is integer millimetres (squared distances, boundaries
// inclusive: at exactly the enter radius an entity enters, at exactly the
// leave radius it stays). Only the map loop touches an AOI; after the
// first ticks it allocates nothing.
package aoi

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// ID is a map-local entity ID (entity.ID).
type ID uint64

// Object is one entity's state for an update.
type Object struct {
	ID  ID
	Pos geom.Pt
	// Observer: the entity has a view (players).
	Observer bool
	// Only, when set, is the one observer that sees the entity (a
	// personal escort NPC, P2-A18); Hide, when set, is the one observer
	// that does not (the stand NPC its escort stands in for).
	Only, Hide ID
}

// Event is one change of a view: Target entered or left Observer's view.
type Event struct {
	Observer, Target ID
	Enter            bool
}

// Config is an AOI's geometry.
type Config struct {
	// Enter and Leave are the radii in millimetres, 0 < Enter ≤ Leave.
	Enter, Leave int64
	// Size is the map's extent in millimetres.
	Size geom.Pt
}

// view is one observer's visible set, sorted by ID.
type view struct {
	ids  []ID
	tick uint64 // the last update that saw the observer
}

// AOI holds the views of one map.
type AOI struct {
	enter2, leave2 int64
	cell           int64
	cols, rows     int
	cells          [][]int32 // object indices per cell, rebuilt each update
	views          map[ID]*view
	tick           uint64
	events         []Event
	scratch        []ID
}

// New returns an empty AOI.
func New(cfg Config) (*AOI, error) {
	if cfg.Enter <= 0 || cfg.Leave < cfg.Enter || cfg.Size.X <= 0 || cfg.Size.Y <= 0 {
		return nil, fmt.Errorf("aoi: radii %d..%d mm on a %v mm map", cfg.Enter, cfg.Leave, cfg.Size)
	}
	a := &AOI{enter2: cfg.Enter * cfg.Enter, leave2: cfg.Leave * cfg.Leave, cell: cfg.Leave,
		cols: int(cfg.Size.X/cfg.Leave) + 1, rows: int(cfg.Size.Y/cfg.Leave) + 1, views: map[ID]*view{}}
	a.cells = make([][]int32, a.cols*a.rows)
	return a, nil
}

// cellOf is the grid cell of p, clamped to the map.
func (a *AOI) cellOf(p geom.Pt) (int, int) {
	c := int(min(max(p.X, 0)/a.cell, int64(a.cols-1)))
	r := int(min(max(p.Y, 0)/a.cell, int64(a.rows-1)))
	return c, r
}

// Update recomputes every view from objs (sorted by ID, each ID once) and
// returns the changes in observer then target ID order. The returned slice
// is reused by the next Update. Objects missing from objs leave every view
// they were in; a missing observer's view is dropped without events.
func (a *AOI) Update(objs []Object) []Event {
	a.tick++
	a.events = a.events[:0]
	for i := range a.cells {
		a.cells[i] = a.cells[i][:0]
	}
	for i, o := range objs {
		c, r := a.cellOf(o.Pos)
		a.cells[r*a.cols+c] = append(a.cells[r*a.cols+c], int32(i))
	}
	for i := range objs {
		if objs[i].Observer {
			a.observe(objs, i)
		}
	}
	for id, v := range a.views {
		if v.tick != a.tick {
			delete(a.views, id)
		}
	}
	return a.events
}

// observe recomputes the view of objs[i] and appends its changes.
func (a *AOI) observe(objs []Object, i int) {
	o := objs[i]
	v := a.views[o.ID]
	if v == nil {
		v = &view{}
		a.views[o.ID] = v
	}
	v.tick = a.tick
	a.scratch = a.scratch[:0]
	c, r := a.cellOf(o.Pos)
	for rr := max(r-1, 0); rr <= min(r+1, a.rows-1); rr++ {
		for cc := max(c-1, 0); cc <= min(c+1, a.cols-1); cc++ {
			for _, j := range a.cells[rr*a.cols+cc] {
				if a.sees(o, objs[j], v.ids) {
					a.scratch = append(a.scratch, objs[j].ID)
				}
			}
		}
	}
	slices.Sort(a.scratch)
	a.diff(o.ID, v.ids, a.scratch)
	v.ids = append(v.ids[:0], a.scratch...)
}

// sees decides whether o sees t: within the enter radius, or still within
// the leave radius of a target it already saw.
func (a *AOI) sees(o, t Object, was []ID) bool {
	if t.ID == o.ID || (t.Only != 0 && t.Only != o.ID) || t.Hide == o.ID {
		return false
	}
	d := geom.Dist2(o.Pos, t.Pos)
	if d <= a.enter2 {
		return true
	}
	if d > a.leave2 {
		return false
	}
	_, ok := slices.BinarySearch(was, t.ID)
	return ok
}

// diff appends the enters and leaves between two sorted views.
func (a *AOI) diff(obs ID, old, cur []ID) {
	i, j := 0, 0
	for i < len(old) || j < len(cur) {
		switch {
		case j == len(cur) || (i < len(old) && old[i] < cur[j]):
			a.events = append(a.events, Event{Observer: obs, Target: old[i]})
			i++
		case i == len(old) || cur[j] < old[i]:
			a.events = append(a.events, Event{Observer: obs, Target: cur[j], Enter: true})
			j++
		default:
			i++
			j++
		}
	}
}

// Visible is observer's current view in ID order, or nil. The slice is
// the AOI's own and valid until the next Update.
func (a *AOI) Visible(observer ID) []ID {
	if v := a.views[observer]; v != nil {
		return v.ids
	}
	return nil
}

// Admit gives observer o, joining between updates, its view among objs
// at once: every object within the enter radius except o itself. The next
// Update diffs against this view, so those objects do not enter again;
// the others' views are untouched (they see o enter on the next Update).
// Returns the view (the AOI's own slice). Joins are rare: this allocates.
func (a *AOI) Admit(o Object, objs []Object) []ID {
	v := &view{tick: a.tick}
	for _, t := range objs {
		if a.sees(o, t, nil) {
			v.ids = append(v.ids, t.ID)
		}
	}
	slices.Sort(v.ids)
	a.views[o.ID] = v
	return v.ids
}
