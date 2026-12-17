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
// (test_) are skipped.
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
		if e.IsDir() && !strings.HasPrefix(e.Name(), mapsrc.TestPrefix) {
			if _, err := os.Stat(filepath.Join(dir, e.Name(), mapsrc.SourceFile)); err == nil {
				ids = append(ids, e.Name())
			}
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return nil, fmt.Errorf("地图源目录 %s 没有可运行的地图", dir)
	}
	out := make([]Map, 0, len(ids))
	for _, id := range ids {
		m, err := load(filepath.Join(dir, id, mapsrc.SourceFile), id, rules, snap)
		if err != nil {
			return nil, fmt.Errorf("地图 %s：%w", id, err)
		}
		out = append(out, m)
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

func load(file, id string, rules mapbake.Rules, snap *gamedata.Snapshot) (Map, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return Map{}, err
	}
	baked, err := mapbake.Bake(src, rules)
	if err != nil {
		return Map{}, err
	}
	var head struct {
		ContentHash string `json:"content_hash"`
	}
	if err := json.Unmarshal(baked.Bake, &head); err != nil || head.ContentHash == "" {
		return Map{}, fmt.Errorf("烘焙产物没有 content_hash：%v", err)
	}
	sc, err := mapdata.SceneOf(snap, id)
	if err != nil {
		return Map{}, err
	}
	m, err := mapdata.Load(baked.Bake, mapdata.Options{Scene: sc, Source: src})
	if err != nil {
		return Map{}, err
	}
	return Map{ID: id, Map: m, ContentHash: head.ContentHash}, nil
}
