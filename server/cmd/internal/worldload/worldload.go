// Package worldload loads the validated configuration and bakes the map
// sources in process, with the same rules as make maps (shj-mapbake). The
// game server runs the result; shj-bot plans its routes on the same maps.
package worldload

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// Map is one baked, verified map.
type Map struct {
	ID          string
	Map         *mapdata.Map
	ContentHash string
}

// Config loads the schemas and the configuration; any invalid table fails
// the whole load.
func Config(configDir, schemaDir string) (*gamedata.Snapshot, error) {
	reg, err := schema.Load(schemaDir)
	if err != nil {
		return nil, fmt.Errorf("加载 Schema %s：%w", schemaDir, err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.System{}}).Load(configDir)
	if err != nil {
		return nil, fmt.Errorf("配置校验失败（%s）：%w", configDir, err)
	}
	return snap, nil
}

// Maps bakes every map source under dir in process, so the bake and its
// content hash are the bytes the client reads from dist/maps. Sample maps
// (test_) are skipped, except test range fields (map_type TEST_RANGE,
// P1-D15 follow-up): those load too, and Map.Map.IsTestRange tells them
// apart from the open-world maps.
func Maps(dir string, snap *gamedata.Snapshot) ([]Map, error) {
	rules, err := bakeRules(snap)
	if err != nil {
		return nil, err
	}
	// Solid props (P2-D18): the same footprint table as make maps.
	if rules.Footprints, err = mapbake.LoadFootprints(dir); err != nil {
		return nil, fmt.Errorf("地图源目录 %s：%w", dir, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("地图源目录 %s：%w", dir, err)
	}
	var ids []string
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(dir, e.Name(), mapsrc.SourceFile)); e.IsDir() && err == nil {
			ids = append(ids, e.Name())
		}
	}
	sort.Strings(ids)
	out := make([]Map, 0, len(ids))
	open := 0
	for _, id := range ids {
		m, ok, err := load(filepath.Join(dir, id, mapsrc.SourceFile), id, rules, snap)
		if err != nil {
			return nil, fmt.Errorf("地图 %s：%w", id, err)
		}
		if ok {
			out = append(out, m)
			if !m.Map.IsTestRange() {
				open++
			}
		}
	}
	if open == 0 {
		return nil, fmt.Errorf("地图源目录 %s 没有可运行的地图", dir)
	}
	return out, nil
}

func bakeRules(snap *gamedata.Snapshot) (mapbake.Rules, error) {
	ps, ok := snap.ParamSet(mapbake.RulesParamSet)
	if !ok {
		return mapbake.Rules{}, fmt.Errorf("配置缺参数集 %s", mapbake.RulesParamSet)
	}
	class, ok := snap.ParamSet(mapbake.ClassParamSet)
	if !ok {
		return mapbake.Rules{}, fmt.Errorf("配置缺参数集 %s", mapbake.ClassParamSet)
	}
	return mapbake.RulesFromParams(ps, class)
}

// load bakes and loads one map source; ok is false for a test_ sample
// map that is no test range field (skipped).
func load(file, id string, rules mapbake.Rules, snap *gamedata.Snapshot) (Map, bool, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return Map{}, false, err
	}
	parsed, err := mapbake.Parse(src)
	if err != nil {
		return Map{}, false, err
	}
	testRange := parsed.Type == mapbake.TypeTestRange
	if strings.HasPrefix(id, mapsrc.TestPrefix) && !testRange {
		return Map{}, false, nil
	}
	baked, err := mapbake.Bake(src, rules)
	if err != nil {
		return Map{}, false, err
	}
	var head struct {
		ContentHash string `json:"content_hash"`
	}
	if err := json.Unmarshal(baked.Bake, &head); err != nil || head.ContentHash == "" {
		return Map{}, false, fmt.Errorf("烘焙产物没有 content_hash：%v", err)
	}
	var m *mapdata.Map
	if testRange {
		m, err = mapdata.LoadTestRange(baked.Bake, src)
	} else {
		var sc mapdata.Scene
		if sc, err = mapdata.SceneOf(snap, id); err != nil {
			return Map{}, false, err
		}
		m, err = mapdata.Load(baked.Bake, mapdata.Options{Scene: sc, Source: src})
	}
	if err != nil {
		return Map{}, false, err
	}
	return Map{ID: id, Map: m, ContentHash: head.ContentHash}, true, nil
}
