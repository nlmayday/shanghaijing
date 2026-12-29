package check

import (
	"fmt"
	"path"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// requireMaps disables the map checks when no map sources were loaded.
func requireMaps(c *Context) string {
	if c.Maps == nil {
		return "未加载地图源文件（data/maps）：只有 shj-cfg check 读取"
	}
	return ""
}

// checkMapSources is CFG-X-MAP-SOURCE: the problems mapsrc.Load found in the
// map source files (data/maps/README.md §2.5).
func checkMapSources(c *Context) []Finding {
	out := make([]Finding, 0, len(c.Maps.Issues))
	for _, is := range c.Maps.Issues {
		out = append(out, Finding{Check: ExtraMapSource, File: is.File, Path: is.Path,
			Message: is.Check + ": " + is.Message, Blocking: true})
	}
	return out
}

// checkMapRefs is CFG-X-MAP-REFS (DEC-2026-107③, data/maps/README.md §6):
// every x-map-ref value names an object of the declared kind in the map
// source of the row's map_id; world/maps rows have a map source whose
// navmesh_version and size agree; configuration never names a test sample.
func checkMapRefs(c *Context) []Finding {
	var out []Finding
	for _, name := range c.Snap.Tables() {
		tb, ok := c.Schemas.Table(name)
		if !ok {
			continue
		}
		for _, r := range c.rows(name) {
			for _, ref := range tb.Refs(r.Data) {
				if ref.Kind == schema.RefMap {
					out = append(out, c.mapRef(r, ref)...)
				}
			}
		}
	}
	for _, r := range c.rows("world/maps") {
		out = append(out, c.mapRow(r)...)
		out = append(out, c.campPoint(r)...)
	}
	out = append(out, c.respawnNameKeys()...)
	out = append(out, c.markerArtIDs()...)
	return append(out, c.newCharacterSpawn()...)
}

// markerArtIDs checks every marker's art_id and every prop's art_id and
// corner_art_id against the asset manifest's resource IDs. Without a
// catalog (no -text) nothing is checked.
func (c *Context) markerArtIDs() []Finding {
	if c.Text == nil || c.Text.Resources == nil {
		return nil
	}
	var out []Finding
	for _, id := range c.Maps.IDs() {
		m, _ := c.Maps.Map(id)
		for _, a := range m.MarkerArtIDs() {
			if !c.Text.Resources[a.Key] {
				out = append(out, Finding{Check: ExtraMapRefs, File: m.File, Row: a.ID, Path: a.Path, Blocking: true,
					Message: fmt.Sprintf("marker %s art_id %s not in the asset manifest", a.ID, a.Key)})
			}
		}
		for _, a := range m.PropArtIDs() {
			if !c.Text.Resources[a.Key] {
				field := path.Base(a.Path)
				out = append(out, Finding{Check: ExtraMapRefs, File: m.File, Row: a.ID, Path: a.Path, Blocking: true,
					Message: fmt.Sprintf("prop %s %s %s not in the asset manifest", a.ID, field, a.Key)})
			}
		}
	}
	return out
}

// respawnNameKeys checks every respawn point's name_key against the text
// catalog (DEC-2026-131②). Without a catalog (no -text) nothing is checked.
func (c *Context) respawnNameKeys() []Finding {
	if c.Text == nil || c.Text.Keys == nil {
		return nil
	}
	var out []Finding
	for _, id := range c.Maps.IDs() {
		m, _ := c.Maps.Map(id)
		for _, nk := range m.RespawnNameKeys() {
			if !c.Text.Keys[nk.Key] {
				out = append(out, Finding{Check: ExtraMapRefs, File: m.File, Row: nk.ID, Path: nk.Path, Blocking: true,
					Message: fmt.Sprintf("respawn point %s name_key %s not in the localization table", nk.ID, nk.Key)})
			}
		}
	}
	return out
}

// newCharacterSpawnSet is the parameter set naming the map and the player
// spawn point a new character first enters (ISS-154).
const newCharacterSpawnSet = "NEW-CHARACTER-SPAWN-V1"

// newCharacterSpawn checks that the new-character spawn names a real map
// and one of its spawn_points.
func (c *Context) newCharacterSpawn() []Finding {
	ps, ok := c.Snap.ParamSet(newCharacterSpawnSet)
	if !ok || ps.Status == "deprecated" || ps.Status == "disabled" {
		return nil
	}
	file := "world/params/" + newCharacterSpawnSet + ".yaml"
	bad := func(path, format string, args ...any) []Finding {
		return []Finding{{Check: ExtraMapRefs, File: file, Row: newCharacterSpawnSet, Path: path,
			Message: fmt.Sprintf(format, args...), Blocking: true}}
	}
	value := func(key string) string { s, _ := ps.Params[key].Value.(string); return s }
	// The optional hub map, discovered by every character from the start (ISS-321).
	if hub := value("new_character_spawn.hub_map_id"); hub != "" {
		if strings.HasPrefix(hub, mapsrc.TestPrefix) {
			return bad("/params/new_character_spawn.hub_map_id", "map %s is a test sample (%s prefix); configuration may not use it", hub, mapsrc.TestPrefix)
		}
		if _, ok := c.Maps.Map(hub); !ok {
			return bad("/params/new_character_spawn.hub_map_id", "map %s has no source file data/maps/%s/%s", hub, hub, mapsrc.SourceFile)
		}
	}
	mapID, point := value("new_character_spawn.map_id"), value("new_character_spawn.spawn_point_id")
	if strings.HasPrefix(mapID, mapsrc.TestPrefix) {
		return bad("/params/new_character_spawn.map_id", "map %s is a test sample (%s prefix); configuration may not use it", mapID, mapsrc.TestPrefix)
	}
	m, ok := c.Maps.Map(mapID)
	if !ok {
		return bad("/params/new_character_spawn.map_id", "map %s has no source file data/maps/%s/%s", mapID, mapID, mapsrc.SourceFile)
	}
	kind, ok := m.Kind(point)
	switch {
	case !ok:
		return bad("/params/new_character_spawn.spawn_point_id", "map point %s not found in %s", point, m.File)
	case kind != "spawn_points":
		return bad("/params/new_character_spawn.spawn_point_id", "map object %s is %s, new_character_spawn wants spawn_points", point, kind)
	}
	return nil
}

func (c *Context) mapRef(r gamedata.Row, ref schema.Ref) []Finding {
	id := str(r.Data, "map_id")
	if id == "" {
		return []Finding{fail(ExtraMapRefs, r, ref.Path, "map point %s is named but the row has no map_id", ref.Value)}
	}
	m, f := c.sourceOf(r, id)
	if m == nil {
		return f
	}
	got, ok := m.Kind(ref.Value)
	switch {
	case !ok:
		return []Finding{fail(ExtraMapRefs, r, ref.Path, "map point %s not found in %s", ref.Value, m.File)}
	case got != ref.Target:
		return []Finding{fail(ExtraMapRefs, r, ref.Path, "map object %s is %s, field %s wants %s", ref.Value, got, ref.Field, ref.Target)}
	}
	return nil
}

// sourceOf finds the map source of a configured map_id; test samples, test
// range fields (map_type TEST_RANGE) and missing sources are findings.
func (c *Context) sourceOf(r gamedata.Row, id string) (*mapsrc.Map, []Finding) {
	if strings.HasPrefix(id, mapsrc.TestPrefix) {
		return nil, []Finding{fail(ExtraMapRefs, r, "/map_id", "map %s is a test sample (%s prefix); configuration may not use it", id, mapsrc.TestPrefix)}
	}
	m, ok := c.Maps.Map(id)
	if !ok {
		return nil, []Finding{fail(ExtraMapRefs, r, "/map_id", "map %s has no source file data/maps/%s/%s", id, id, mapsrc.SourceFile)}
	}
	if m.Type == mapsrc.TypeTestRange { // P1-D15 follow-up: test ranges are no configured world maps
		return nil, []Finding{fail(ExtraMapRefs, r, "/map_id", "map %s is map_type %s; configuration may not use it", id, mapsrc.TypeTestRange)}
	}
	return m, nil
}

// mapRow checks a world/maps row against its map source.
func (c *Context) mapRow(r gamedata.Row) []Finding {
	m, out := c.sourceOf(r, str(r.Data, "map_id"))
	if m == nil {
		return out
	}
	if v, _ := intv(r.Data, "navmesh_version"); v != m.NavmeshVersion {
		out = append(out, fail(ExtraMapRefs, r, "/navmesh_version", "navmesh_version %d, map source %s has %d", v, m.File, m.NavmeshVersion))
	}
	b := obj(r.Data, "bounds_m")
	want := [4]int64{0, 0, m.SizeMM[0], m.SizeMM[1]}
	for i, k := range []string{"min_x", "min_y", "max_x", "max_y"} {
		if got, ok := mapsrc.MM(b[k]); !ok || got != want[i] {
			out = append(out, fail(ExtraMapRefs, r, "/bounds_m/"+k, "bounds_m.%s is %v m, map source %s gives %s",
				k, b[k], m.File, metres(want[i])))
		}
	}
	return out
}

func metres(mm int64) string { return fmt.Sprintf("%d.%03d m", mm/1000, mm%1000) }
