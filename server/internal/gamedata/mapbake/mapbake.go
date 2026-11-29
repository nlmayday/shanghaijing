// Package mapbake bakes a map source data/maps/<map_id>/map.yaml into the
// bake product map.bake.json, the boundary probes map.probes.json and a
// debug picture (data/maps/README.md §4, §5; P1-D02). It also runs the
// geometry and level-design checks the bake must pass (03_content/10§6, §7;
// 02_requirements/09§10.1): polygon validity, bounds, points in blockers,
// reachability, and the distance rules from WORLD-MAP-RULES-V1.
//
// Every judgement is in integer millimetres (README §4.5); the only floating
// point is the probe placement that README §5.1 defines in double precision.
package mapbake

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// Output file names inside dist/maps/<map_id>/ (data/maps/README.md §1).
const (
	BakeFile   = "map.bake.json"
	ProbesFile = "map.probes.json"
	DebugFile  = "map.debug.svg"
)

// RulesParamSet is the parameter set holding the distance rules, and its keys.
const (
	RulesParamSet      = "WORLD-MAP-RULES-V1"
	paramSpawnSafeGap  = "map_rules.spawn_circle_safe_zone_gap_m"
	paramBlockerLoopGM = "map_rules.blocker_main_loop_gap_m"
)

// Check labels of the issues Check reports.
const (
	CheckGeometry    = "MAP-GEOMETRY"     // polygon validity and bounds
	CheckCamera      = "MAP-CAMERA"       // scene zoom and camera zones
	CheckPoint       = "MAP-POINT"        // a point lies in a blocker
	CheckReach       = "MAP-REACH"        // two spawn/respawn points, or a pool, cannot be reached
	CheckCampPath    = "MAP-CAMP-PATH"    // a spawn circle has no path to the camp safe zone
	CheckSpawnSafe   = "MAP-SPAWN-SAFE"   // spawn circle edge too close to a safe zone edge
	CheckBlockerLoop = "MAP-BLOCKER-LOOP" // blocker too close to a main loop route
	CheckProbe       = "MAP-PROBE"        // probe segment names repeat
)

// Rules are the distance rules. Distance false skips the distance-type
// checks (sample maps are too small for them, data/maps/README.md §7).
type Rules struct {
	Distance         bool
	SpawnSafeGapMM   int64
	BlockerLoopGapMM int64
}

// RulesFromParams reads the distance rules from WORLD-MAP-RULES-V1, with
// Distance on.
func RulesFromParams(ps gamedata.ParamSet) (Rules, error) {
	r := Rules{Distance: true}
	for key, dst := range map[string]*int64{paramSpawnSafeGap: &r.SpawnSafeGapMM, paramBlockerLoopGM: &r.BlockerLoopGapMM} {
		p, ok := ps.Params[key]
		if !ok {
			return Rules{}, fmt.Errorf("%s: parameter %s missing", RulesParamSet, key)
		}
		mm, ok := mapsrc.MM(p.Value)
		if !ok || mm <= 0 {
			return Rules{}, fmt.Errorf("%s: parameter %s is not a positive metre value", RulesParamSet, key)
		}
		*dst = mm
	}
	return r, nil
}

// Issue is one problem found in a map source, naming the object.
type Issue struct {
	Check   string
	Object  string // object ID, or "" for the map itself
	Message string
}

func (i Issue) String() string {
	if i.Object == "" {
		return fmt.Sprintf("[%s] %s", i.Check, i.Message)
	}
	return fmt.Sprintf("[%s] %s: %s", i.Check, i.Object, i.Message)
}

// IssuesError rejects a bake that has issues.
type IssuesError struct {
	MapID  string
	Issues []Issue
}

func (e *IssuesError) Error() string {
	lines := make([]string, len(e.Issues))
	for i, is := range e.Issues {
		lines[i] = is.String()
	}
	return fmt.Sprintf("map %s rejected (%d issue(s)):\n%s", e.MapID, len(e.Issues), strings.Join(lines, "\n"))
}

// Result is a successful bake.
type Result struct {
	Map    *Map
	Bake   []byte // map.bake.json
	Probes []byte // map.probes.json
	Debug  []byte // map.debug.svg
}

// Bake parses a map source, checks it and produces the three outputs. The
// probe segments come from the source (DEC-2026-111①). Issues come back as
// *IssuesError.
func Bake(src []byte, rules Rules) (*Result, error) {
	m, err := Parse(src)
	if err != nil {
		return nil, err
	}
	if issues := Check(m, rules); len(issues) > 0 {
		return nil, &IssuesError{MapID: m.ID, Issues: issues}
	}
	return &Result{Map: m, Bake: Product(m), Probes: Probes(m), Debug: DebugSVG(m)}, nil
}
