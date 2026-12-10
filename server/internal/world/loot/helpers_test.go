package loot

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

var repo struct {
	once  sync.Once
	snap  *gamedata.Snapshot
	rules Rules
	err   error
}

// repoConfig loads data/config once for the package's tests.
func repoConfig(tb testing.TB) (*gamedata.Snapshot, Rules) {
	tb.Helper()
	repo.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			repo.err = err
			return
		}
		clk := clock.NewFake(time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
		if repo.snap, err = (&gamedata.Loader{Schemas: reg, Clock: clk}).Load(filepath.Join(data, "config")); err != nil {
			repo.err = err
			return
		}
		repo.rules, repo.err = RulesFrom(repo.snap)
	})
	if repo.err != nil {
		tb.Fatal(repo.err)
	}
	return repo.snap, repo.rules
}
