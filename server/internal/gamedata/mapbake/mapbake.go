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

// RulesParamSet is the parameter set holding the distance rules, and its
// keys; ClassParamSet holds the walking speed the walking-time limits are
// measured at.
const (
	RulesParamSet      = "WORLD-MAP-RULES-V1"
	paramSpawnSafeGap  = "map_rules.spawn_circle_safe_zone_gap_m"
	paramBlockerLoopGM = "map_rules.blocker_main_loop_gap_m"
	// paramTutorialSafeGap is the safe-zone gap of tutorial circles
	// (ISS-330).
	paramTutorialSafeGap = "map_rules.tutorial_spawn_safe_zone_gap_m"
	paramCampToPoolMS    = "map_rules.camp_to_pool_walk_max_ms"
	// P2-D05 level-design distances (03_content/10§2.1, §6; 02_requirements/09§3.1).
	paramGateSpawnGap  = "map_rules.gate_spawn_gap_m"
	paramEliteSafeGap  = "map_rules.elite_boss_safe_zone_gap_m"
	paramEliteSpacing  = "map_rules.elite_spacing_m"
	paramNPCSpacing    = "map_rules.npc_spacing_m"
	paramPoolToExtract = "map_rules.pool_to_extraction_walk_max_ms"
	ClassParamSet      = "CLASS-BASE-STATS-V1"
	paramWalkSpeedMMPS = "base_move_speed_mm_s"
	msPerSecond        = 1000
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
	CheckCampWalk    = "MAP-CAMP-WALK"    // nearest pool too long a walk from a spawn point
	CheckExtractWalk = "MAP-EXTRACT-WALK" // nearest extraction point too long a walk from a pool
	CheckFootprint   = "MAP-FOOTPRINT"    // a footprint object overlaps play space or another footprint
	CheckGround      = "MAP-GROUND"       // a ground layer polygon or path point is outside the map or malformed (DEC-2026-149)
)

// Rules are the distance rules. Distance false skips the distance-type
// checks, walking-time limits included (sample maps are too small for them,
// data/maps/README.md §7).
type Rules struct {
	Distance       bool
	SpawnSafeGapMM int64
	// TutorialSpawnSafeGapMM is the gap a tutorial spawn circle keeps
	// instead (ISS-330).
	TutorialSpawnSafeGapMM int64
	BlockerLoopGapMM       int64
	CampToPoolWalkMS       int64 // 02_requirements/09§3.1
	PoolToExtractWalkMS    int64 // 02_requirements/09§3.1
	WalkSpeedMMPerS        int64 // CLASS-BASE-STATS-V1 base_move_speed_mm_s
	// GateSpawnGapMM is the least gap from an exit circle to a spawn circle,
	// elite spot or boss arena edge (03_content/10§2.1).
	GateSpawnGapMM int64
	// EliteSafeGapMM is the least gap from an elite spot or boss arena edge
	// to a safe zone edge (02_requirements/09§3.1, 03_content/10§7 item 7).
	EliteSafeGapMM int64
	// EliteSpacingMM is the least straight-line distance between two elite
	// spot centres (02_requirements/09§3.1).
	EliteSpacingMM int64
	// NPCSpacingMM is the least distance between two NPC stands
	// (03_content/10§6, §3.6).
	NPCSpacingMM int64
	// Footprints is the prop footprint table (data/maps/prop_footprints.yaml,
	// README §2.7): props and enabled markers whose art it lists become
	// blockers prop:<id>. Nil makes no prop solid (unit fixtures only; make
	// maps, the game server and data-check always pass the table).
	Footprints Footprints
}

// RulesFromParams reads the distance rules from WORLD-MAP-RULES-V1 and the
// walking speed from CLASS-BASE-STATS-V1, with Distance on.
func RulesFromParams(rules, class gamedata.ParamSet) (Rules, error) {
	r := Rules{Distance: true}
	for key, dst := range map[string]*int64{paramSpawnSafeGap: &r.SpawnSafeGapMM, paramBlockerLoopGM: &r.BlockerLoopGapMM,
		paramTutorialSafeGap: &r.TutorialSpawnSafeGapMM, paramGateSpawnGap: &r.GateSpawnGapMM, paramEliteSafeGap: &r.EliteSafeGapMM,
		paramEliteSpacing: &r.EliteSpacingMM, paramNPCSpacing: &r.NPCSpacingMM} {
		p, ok := rules.Params[key]
		if !ok {
			return Rules{}, fmt.Errorf("%s: parameter %s missing", RulesParamSet, key)
		}
		mm, ok := mapsrc.MM(p.Value)
		if !ok || mm <= 0 {
			return Rules{}, fmt.Errorf("%s: parameter %s is not a positive metre value", RulesParamSet, key)
		}
		*dst = mm
	}
	ints := []struct {
		set  gamedata.ParamSet
		name string
		key  string
		dst  *int64
	}{
		{rules, RulesParamSet, paramCampToPoolMS, &r.CampToPoolWalkMS},
		{rules, RulesParamSet, paramPoolToExtract, &r.PoolToExtractWalkMS},
		{class, ClassParamSet, paramWalkSpeedMMPS, &r.WalkSpeedMMPerS},
	}
	for _, it := range ints {
		p, ok := it.set.Params[it.key]
		if !ok {
			return Rules{}, fmt.Errorf("%s: parameter %s missing", it.name, it.key)
		}
		v, ok := p.Value.(int64)
		if !ok || v <= 0 {
			return Rules{}, fmt.Errorf("%s: parameter %s is not a positive integer", it.name, it.key)
		}
		*it.dst = v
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
	if err := addPropBlockers(m, rules.Footprints); err != nil {
		return nil, err
	}
	l := &layout{m: m}
	if issues := check(l, rules); len(issues) > 0 {
		return nil, &IssuesError{MapID: m.ID, Issues: issues}
	}
	return &Result{Map: m, Bake: product(l), Probes: Probes(m), Debug: debugSVG(l)}, nil
}

// layout is a map's blocker geometry and walkability grid, built on first
// use and shared by the check, the product and the debug picture of one
// bake: the grid tests every cell against every blocker, the costliest step
// of a bake, and the map does not change between the three.
type layout struct {
	m  *Map
	g  *geom
	gr *grid
}

func (l *layout) geomGrid() (*geom, *grid) {
	if l.g == nil {
		l.g = newGeom(l.m)
		l.gr = newGrid(l.m, l.g)
	}
	return l.g, l.gr
}
