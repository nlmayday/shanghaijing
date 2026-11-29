package mapdata_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

var (
	repoRoot   = filepath.Join("..", "..", "..", "..")
	sampleDir  = filepath.Join(repoRoot, "data", "maps", "test_s05_square")
	w01Dir     = filepath.Join(repoRoot, "data", "maps", "w01")
	repoConfig = filepath.Join(repoRoot, "data", "config")
	repoSchema = filepath.Join(repoRoot, "data", "schema")
)

func readFile(t testing.TB, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeConfig is a configuration source with only the tables mapdata reads.
type fakeConfig map[string][]map[string]any

func (f fakeConfig) ActiveRows(table string) []map[string]any { return f[table] }

// sceneRules lists the PK scene types of pk/scene_rules the fake configs
// accept; the formal config tests read the real table.
func sceneRules(types ...string) []map[string]any {
	out := make([]map[string]any, len(types))
	for i, st := range types {
		out[i] = map[string]any{"id": st, "scene_type": st, "status": "active"}
	}
	return out
}

func fakeMapConfig(mapID, sceneType string, navmesh int64) fakeConfig {
	row := map[string]any{"id": mapID, "map_id": mapID, "navmesh_version": navmesh, "status": "active"}
	if sceneType != "" {
		row["scene_type"] = sceneType
	}
	return fakeConfig{
		"world/maps":     {row},
		"pk/scene_rules": sceneRules("SAFE", "FIELD", "CAVE_HUANG", "TOURNAMENT"),
	}
}

// sample loads the P1-S05 sample map from its expected bake, with the
// source to check the source hash against.
func sample(t testing.TB) *mapdata.Map {
	t.Helper()
	scene, err := mapdata.SceneOf(fakeMapConfig("test_s05_square", "FIELD", 1), "test_s05_square")
	if err != nil {
		t.Fatal(err)
	}
	m, err := mapdata.Load(readFile(t, filepath.Join(sampleDir, "expected.bake.json")),
		mapdata.Options{Scene: scene, Source: readFile(t, filepath.Join(sampleDir, "map.yaml"))})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// repoSnapshot caches the repository configuration snapshot.
var repoSnap struct {
	once sync.Once
	snap *gamedata.Snapshot
	err  error
}

func repoSnapshot(t testing.TB) *gamedata.Snapshot {
	t.Helper()
	repoSnap.once.Do(func() {
		reg, err := schema.Load(repoSchema)
		if err != nil {
			repoSnap.err = err
			return
		}
		repoSnap.snap, repoSnap.err = (&gamedata.Loader{Schemas: reg}).Load(repoConfig)
	})
	if repoSnap.err != nil {
		t.Fatal(repoSnap.err)
	}
	return repoSnap.snap
}

// w01Bake bakes w01 with the D-line baker (distance rules off: they are the
// baker's concern, not the loader's) and caches the outputs.
var w01Bake struct {
	once sync.Once
	res  *mapbake.Result
	err  error
}

func bakedW01(t testing.TB) *mapbake.Result {
	t.Helper()
	w01Bake.once.Do(func() {
		src, err := os.ReadFile(filepath.Join(w01Dir, "map.yaml"))
		if err != nil {
			w01Bake.err = err
			return
		}
		w01Bake.res, w01Bake.err = mapbake.Bake(src, mapbake.Rules{})
	})
	if w01Bake.err != nil {
		t.Fatal(w01Bake.err)
	}
	return w01Bake.res
}

// w01 loads the w01 bake with its scene read from the formal configuration.
var w01Map struct {
	once sync.Once
	m    *mapdata.Map
	err  error
}

func w01(t testing.TB) *mapdata.Map {
	t.Helper()
	res := bakedW01(t)
	snap := repoSnapshot(t)
	w01Map.once.Do(func() {
		scene, err := mapdata.SceneOf(snap, "w01")
		if err != nil {
			w01Map.err = err
			return
		}
		w01Map.m, w01Map.err = mapdata.Load(res.Bake, mapdata.Options{Scene: scene,
			Source: readFile(t, filepath.Join(w01Dir, "map.yaml"))})
	})
	if w01Map.err != nil {
		t.Fatal(w01Map.err)
	}
	return w01Map.m
}

// probes is map.probes.json (data/maps/README.md §5.1).
type probes struct {
	Points []struct {
		Blocker   string `json:"blocker_id"`
		Edge      int    `json:"edge"`
		K         int    `json:"k"`
		Side      string `json:"side"`
		X         int64  `json:"x_mm"`
		Y         int64  `json:"y_mm"`
		Standable bool   `json:"standable"`
	} `json:"points"`
	Segments []struct {
		Name    string   `json:"name"`
		A       [2]int64 `json:"a_mm"`
		B       [2]int64 `json:"b_mm"`
		Blocked bool     `json:"blocked"`
	} `json:"segments"`
}

func parseProbes(t testing.TB, raw []byte) probes {
	t.Helper()
	var p probes
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func pt(xy [2]int64) mapdata.Point { return mapdata.Point{X: xy[0], Y: xy[1]} }
