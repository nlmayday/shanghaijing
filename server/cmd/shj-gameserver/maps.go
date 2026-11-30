package main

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
	"github.com/nlmayday/shanghaijing/server/internal/world"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// loadedMap is one map the world runs.
type loadedMap struct {
	id    string
	input world.MapInput
}

// loadMaps bakes every map source under dir in process, with the same
// distance rules as make maps (shj-mapbake), so the bake and its content
// hash are the bytes the client reads from dist/maps. Sample maps (test_)
// are not run.
func loadMaps(dir string, snap *gamedata.Snapshot) ([]loadedMap, error) {
	rules, err := bakeRules(snap)
	if err != nil {
		return nil, err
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
	out := make([]loadedMap, 0, len(ids))
	for _, id := range ids {
		m, err := loadMap(filepath.Join(dir, id, mapsrc.SourceFile), id, rules, snap)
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

func loadMap(file, id string, rules mapbake.Rules, snap *gamedata.Snapshot) (loadedMap, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return loadedMap{}, err
	}
	baked, err := mapbake.Bake(src, rules)
	if err != nil {
		return loadedMap{}, err
	}
	var head struct {
		ContentHash string `json:"content_hash"`
	}
	if err := json.Unmarshal(baked.Bake, &head); err != nil || head.ContentHash == "" {
		return loadedMap{}, fmt.Errorf("烘焙产物没有 content_hash：%v", err)
	}
	sc, err := mapdata.SceneOf(snap, id)
	if err != nil {
		return loadedMap{}, err
	}
	m, err := mapdata.Load(baked.Bake, mapdata.Options{Scene: sc, Source: src})
	if err != nil {
		return loadedMap{}, err
	}
	return loadedMap{id: id, input: world.MapInput{Map: m, ContentHash: head.ContentHash}}, nil
}
