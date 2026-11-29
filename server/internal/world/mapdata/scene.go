package mapdata

import "fmt"

// Configuration tables the scene comes from.
const (
	mapsTable       = "world/maps"
	sceneRulesTable = "pk/scene_rules"
)

// Scene is what configuration says about a map: its PK scene type
// (world/maps.scene_type, one of the pk/scene_rules scene types) and the
// navmesh version the bake must carry (data/maps/README.md §6).
type Scene struct {
	MapID          string
	SceneType      string
	NavmeshVersion int64
}

// ConfigSource is the part of a configuration snapshot SceneOf reads;
// *gamedata.Snapshot implements it.
type ConfigSource interface {
	ActiveRows(table string) []map[string]any
}

// SceneOf reads a map's scene from configuration. A map without an active
// world/maps row is ErrNotConfigured; one whose scene type is missing or not
// a pk/scene_rules scene type is ErrNoSceneType.
func SceneOf(src ConfigSource, mapID string) (Scene, error) {
	var row map[string]any
	for _, r := range src.ActiveRows(mapsTable) {
		if r["map_id"] == mapID {
			row = r
			break
		}
	}
	if row == nil {
		return Scene{}, fmt.Errorf("%w: %s", ErrNotConfigured, mapID)
	}
	st, _ := row["scene_type"].(string)
	if st == "" {
		return Scene{}, fmt.Errorf("%w: %s %s has no scene_type", ErrNoSceneType, mapsTable, mapID)
	}
	if !knownSceneType(src, st) {
		return Scene{}, fmt.Errorf("%w: %s %s scene_type %s is not in %s", ErrNoSceneType, mapsTable, mapID, st, sceneRulesTable)
	}
	nv, ok := row["navmesh_version"].(int64)
	if !ok || nv <= 0 {
		return Scene{}, fmt.Errorf("%w: %s %s navmesh_version %v", ErrNavmeshVersion, mapsTable, mapID, row["navmesh_version"])
	}
	return Scene{MapID: mapID, SceneType: st, NavmeshVersion: nv}, nil
}

func knownSceneType(src ConfigSource, st string) bool {
	for _, r := range src.ActiveRows(sceneRulesTable) {
		if r["scene_type"] == st {
			return true
		}
	}
	return false
}
