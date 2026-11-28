package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// repoOccupancy is the B line expectation file of the quest content items,
// relative to the repository root; shj-sim ledger reads the same file while
// quest content is not configured (P2, P7).
var repoOccupancy = filepath.Join("server", "internal", "rules", "econ", "testdata", "quest_occupancy.txt")

// occupancyPath is the named file, or the repository file next to the
// configuration's data/ directory; "" with named false when neither applies.
func occupancyPath(o options) (path string, named bool) {
	if o.occupancy != "" {
		return o.occupancy, true
	}
	root := filepath.Dir(filepath.Dir(filepath.Clean(o.configDir)))
	return filepath.Join(root, repoOccupancy), false
}

// loadOccupancy reads the quest content items for the reward ledger. A named
// file must exist; the repository default is skipped when absent.
func loadOccupancy(o options) (map[build.RealmID][]econ.ContentItem, error) {
	path, named := occupancyPath(o)
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) && !named {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("quest occupancy: %w", err)
	}
	defer f.Close()
	occ, err := sim.ParseQuestOccupancy(f)
	if err != nil {
		return nil, fmt.Errorf("quest occupancy %s: %w", path, err)
	}
	return occ, nil
}
