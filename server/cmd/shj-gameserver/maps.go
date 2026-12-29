package main

import (
	"github.com/nlmayday/shanghaijing/server/cmd/internal/worldload"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/world"
)

// loadedMap is one map the world runs.
type loadedMap struct {
	id    string
	input world.MapInput
}

// loadMaps bakes every map source under dir in process with the same rules
// as make maps (worldload.Maps). Sample maps (test_) are not run; test
// range fields (map_type TEST_RANGE) load for the private test ranges.
func loadMaps(dir string, snap *gamedata.Snapshot) ([]loadedMap, error) {
	maps, err := worldload.Maps(dir, snap)
	if err != nil {
		return nil, err
	}
	out := make([]loadedMap, 0, len(maps))
	for _, m := range maps {
		out = append(out, loadedMap{id: m.ID, input: world.MapInput{Map: m.Map, ContentHash: m.ContentHash}})
	}
	return out, nil
}
