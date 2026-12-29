package check

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

func requireBake(c *Context) string {
	if r := requireMaps(c); r != "" {
		return r
	}
	return requireScope(c)
}

// bakeRules reads the distance rules from the snapshot; a test_ sample
// (untyped: a TEST_RANGE map keeps the rules, P1-D15 follow-up), or a
// snapshot without the parameter sets, bakes with the distance rules off.
func bakeRules(c *Context, m *mapsrc.Map) (mapbake.Rules, error) {
	if strings.HasPrefix(m.ID, mapsrc.TestPrefix) && m.Type != mapsrc.TypeTestRange {
		return mapbake.Rules{}, nil
	}
	rules, ok1 := c.Snap.ParamSet(mapbake.RulesParamSet)
	class, ok2 := c.Snap.ParamSet(mapbake.ClassParamSet)
	if !ok1 || !ok2 {
		return mapbake.Rules{}, nil
	}
	return mapbake.RulesFromParams(rules, class)
}

// checkMapBake is CFG-X-MAP-BAKE: each map the stage scope list enables bakes
// without a problem of the map tool (so the spawn and respawn points reach
// each other, DEC-2026-111), and the navmesh version and the content hash of
// the bake product equal the ones the list pins. Geometry is edited ->
// the hash moves -> the version has to be raised and the pin renewed in the
// same change.
func checkMapBake(c *Context) []Finding {
	var out []Finding
	for _, sm := range c.Scope.Maps {
		out = append(out, c.bakeOne(sm, "maps", false)...)
	}
	// Test range fields (P1-D15 follow-up): pinned and checked the same way.
	for _, sm := range c.Scope.RangeMaps {
		out = append(out, c.bakeOne(sm, "range_maps", true)...)
	}
	return out
}

// bakeOne bakes one pinned map of the scope list named list; testRange
// says the list holds test range fields (map_type TEST_RANGE) and no other.
func (c *Context) bakeOne(sm ScopeMap, list string, testRange bool) []Finding {
	bad := func(file, path, format string, args ...any) []Finding {
		return []Finding{{Check: ExtraMapBake, File: file, Row: sm.ID, Path: path, Message: fmt.Sprintf(format, args...), Blocking: true}}
	}
	m, ok := c.Maps.Map(sm.ID)
	if !ok {
		return bad("stage_scope", "/"+list, "map %s has no source file data/maps/%s/%s", sm.ID, sm.ID, mapsrc.SourceFile)
	}
	switch isRange := m.Type == mapsrc.TypeTestRange; {
	case testRange && !isRange:
		return bad("stage_scope", "/"+list, "map %s is not map_type %s: range_maps holds test range fields only", sm.ID, mapsrc.TypeTestRange)
	case !testRange && isRange:
		return bad("stage_scope", "/"+list, "map %s is map_type %s: a test range is no open-world map, pin it in range_maps", sm.ID, mapsrc.TypeTestRange)
	}
	src, err := os.ReadFile(m.File)
	if err != nil {
		return bad(m.File, "", "read map source: %v", err)
	}
	rules, err := bakeRules(c, m)
	if err != nil {
		return bad(m.File, "", "distance rules: %v", err)
	}
	// Solid props (P2-D18): the footprint table next to the map sources.
	if c.Maps.Footprints != nil {
		if rules.Footprints, err = mapbake.ParseFootprints(c.Maps.Footprints); err != nil {
			return bad(m.File, "", "prop footprint table: %v", err)
		}
	}
	res, err := mapbake.Bake(src, rules)
	var ie *mapbake.IssuesError
	switch {
	case errors.As(err, &ie):
		var out []Finding
		for _, is := range ie.Issues {
			out = append(out, bad(m.File, "/"+is.Object, "%s", is)...)
		}
		return out
	case err != nil:
		return bad(m.File, "", "bake: %v", err)
	}
	var out []Finding
	if m.NavmeshVersion != sm.NavmeshVersion {
		out = append(out, bad("stage_scope", "/"+list+"/navmesh_version", "navmesh_version %d in the stage scope list, map source %s has %d", sm.NavmeshVersion, m.File, m.NavmeshVersion)...)
	}
	var product struct {
		Hash string `json:"content_hash"`
	}
	if err := json.Unmarshal(res.Bake, &product); err != nil {
		return append(out, bad(m.File, "", "bake product: %v", err)...)
	}
	if product.Hash != sm.BakeContentHash {
		out = append(out, bad("stage_scope", "/"+list+"/bake_content_hash",
			"bake_content_hash %s in the stage scope list, the bake product of %s hashes to %s: if the geometry changed, raise navmesh_version and renew the pin together",
			sm.BakeContentHash, m.File, product.Hash)...)
	}
	return out
}
