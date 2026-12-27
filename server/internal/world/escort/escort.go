// Package escort is the escort objectives' world source (P2-A18;
// 02_requirements/14 §5 护送: the NPC reaching checkpoints, the escorter
// within the escort radius, a stuck NPC back to the nearest checkpoint;
// 03_content/08 §2 SQ101). A configured escort (quest/escorts) is an NPC,
// an ordered list of checkpoint markers on its map and a mechanic event
// handed out once per checkpoint reached. This package is the
// configuration and the pure state of one escort in progress (Run); the
// scene owns the runs, moves the NPC and hands the facts out of the map
// loop. No code branches on an escort or quest ID.
package escort

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Table is the configuration table of the escorts.
const Table = "quest/escorts"

// ErrConfig: an escort row the runtime cannot use.
var ErrConfig = errors.New("escort: invalid configuration")

// Def is one configured escort.
type Def struct {
	ID, Map, NPC, Mechanic string
	// Checkpoints are the route's markers in order; the last is the end.
	Checkpoints []string
	// Speed is the escort NPC's move speed (mm/s).
	Speed int64
	// Radius: the escorter keeps within it; StartRadius: of the NPC's
	// stand to start; StuckMin: the least progress per StuckWindow.
	Radius, StartRadius, StuckMin num.Millimetres
	// WaitAfter and AbandonAfter: away from the radius that long the NPC
	// waits, or the escort ends.
	WaitAfter, AbandonAfter, StuckWindow num.Millis
}

// Point is a resolved checkpoint: its marker's circle.
type Point struct {
	Center geom.Pt
	Radius num.Millimetres
}

// Route is a Def with its checkpoints resolved on its map.
type Route struct {
	Def
	Points []Point
}

// Set is the escorts by map and NPC, one per NPC.
type Set struct {
	byMap map[string][]Def
}

// SetFrom parses the escorts rows (active rows: the caller filters).
func SetFrom(rows []map[string]any) (*Set, error) {
	s := &Set{byMap: map[string][]Def{}}
	npcs, mechs := map[string]string{}, map[string]string{}
	for _, r := range rows {
		d, err := defFrom(r)
		if err != nil {
			return nil, err
		}
		if other, dup := npcs[d.NPC]; dup {
			return nil, fmt.Errorf("%w: escorts %s and %s share NPC %s", ErrConfig, other, d.ID, d.NPC)
		}
		if other, dup := mechs[d.Mechanic]; dup {
			return nil, fmt.Errorf("%w: escorts %s and %s share mechanic_event_id %s", ErrConfig, other, d.ID, d.Mechanic)
		}
		npcs[d.NPC], mechs[d.Mechanic] = d.ID, d.ID
		s.byMap[d.Map] = append(s.byMap[d.Map], d)
	}
	return s, nil
}

func defFrom(r map[string]any) (Def, error) {
	d := Def{ID: str(r, "escort_id"), Map: str(r, "map_id"), NPC: str(r, "npc_id"), Mechanic: str(r, "mechanic_event_id"),
		Speed: whole(r["move_speed_mm_s"]), Radius: metres(r["escort_radius_m"]), StartRadius: metres(r["start_radius_m"]),
		StuckMin: metres(r["stuck_min_move_m"]), WaitAfter: num.Millis(whole(r["wait_after_ms"])),
		AbandonAfter: num.Millis(whole(r["abandon_after_ms"])), StuckWindow: num.Millis(whole(r["stuck_window_ms"]))}
	if d.ID == "" {
		d.ID = str(r, "id")
	}
	list, _ := r["checkpoint_marker_ids"].([]any)
	for _, v := range list {
		m, _ := v.(string)
		if m == "" || slices.Contains(d.Checkpoints, m) {
			return Def{}, fmt.Errorf("%w: escort %s checkpoint_marker_ids %v: empty or repeated marker", ErrConfig, d.ID, list)
		}
		d.Checkpoints = append(d.Checkpoints, m)
	}
	switch {
	case d.ID == "" || d.Map == "" || d.NPC == "" || d.Mechanic == "":
		return Def{}, fmt.Errorf("%w: escort %q needs escort_id, map_id, npc_id and mechanic_event_id", ErrConfig, d.ID)
	case len(d.Checkpoints) == 0:
		return Def{}, fmt.Errorf("%w: escort %s has no checkpoint", ErrConfig, d.ID)
	case d.Speed <= 0 || d.Radius <= 0 || d.StartRadius <= 0 || d.StuckMin <= 0 || d.StuckWindow <= 0:
		return Def{}, fmt.Errorf("%w: escort %s needs a positive speed, radii, stuck window and stuck distance", ErrConfig, d.ID)
	case d.WaitAfter < 0 || d.AbandonAfter < d.WaitAfter || d.AbandonAfter <= 0:
		return Def{}, fmt.Errorf("%w: escort %s abandon_after_ms %d before wait_after_ms %d", ErrConfig, d.ID, d.AbandonAfter,
			d.WaitAfter)
	}
	return d, nil
}

// ForNPC is the escort of NPC npc on map mapID.
func (s *Set) ForNPC(mapID, npc string) (Def, bool) {
	if s == nil {
		return Def{}, false
	}
	for _, d := range s.byMap[mapID] {
		if d.NPC == npc {
			return d, true
		}
	}
	return Def{}, false
}

// ForMap is map mapID's escorts in row order.
func (s *Set) ForMap(mapID string) []Def {
	if s == nil {
		return nil
	}
	return slices.Clone(s.byMap[mapID])
}

// Root is the root event of checkpoint n (1-based) of escort id for a
// character on a map: fixed, so a replay, a retry or a restart that
// reaches the checkpoint again counts once per objective.
func Root(character int64, mapID, id string, n int) string {
	return fmt.Sprintf("escort:%d:%s:%s:%d", character, mapID, id, n)
}

func str(r map[string]any, k string) string {
	s, _ := r[k].(string)
	return s
}

// whole reads an integer column (YAML gives int64; JSON-ish sources float64).
func whole(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case float64:
		if x == float64(int64(x)) {
			return int64(x)
		}
	}
	return 0
}

// metres reads a metre column as whole millimetres: an integer, or a
// decimal literal with at most three places (data/README.md §5; the
// loader's yamlx.Decimal, ISS-365④) read without floats; 0 when
// unreadable (every metre column must be positive, so it is refused).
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
