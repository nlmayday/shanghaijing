package main

import (
	"path/filepath"
	"sync"
	"testing"
)

var repo struct {
	once sync.Once
	env  Env
	err  error
}

// repoEnv loads data/config once for the package's tests.
func repoEnv(tb testing.TB) Env {
	tb.Helper()
	repo.once.Do(func() {
		cfg := filepath.Join("..", "..", "..", "data", "config")
		repo.env, repo.err = LoadEnv(cfg, filepath.Join(filepath.Dir(cfg), "schema"))
	})
	if repo.err != nil {
		tb.Fatal(repo.err)
	}
	return repo.env
}

// stratumOf is the offline stratum of tier with deaths draws.
func stratumOf(tb testing.TB, env Env, tier string) Stratum {
	tb.Helper()
	for _, s := range OfflineStrata(env) {
		if string(s.Tier) == tier {
			return s
		}
	}
	tb.Fatalf("no offline stratum for %s", tier)
	return Stratum{}
}

// records plans n fixed-seed deaths of s through the game server's planner.
func records(tb testing.TB, env Env, s Stratum, n int64) []Death {
	tb.Helper()
	out := make([]Death, 0, n)
	for i := range n {
		d, err := PlanDeath(env, s, 1, i)
		if err != nil {
			tb.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

var boss struct {
	once sync.Once
	ds   []Death
}

// bossRecords is 20 000 fixed-seed region boss deaths, planned once for the
// package; each call returns a copy the test may change.
func bossRecords(tb testing.TB, env Env) []Death {
	tb.Helper()
	boss.once.Do(func() { boss.ds = records(tb, env, stratumOf(tb, env, "REGION_BOSS"), 20_000) })
	out := make([]Death, len(boss.ds))
	for i, d := range boss.ds {
		d.Rolls = append([]Roll(nil), d.Rolls...)
		out[i] = d
	}
	return out
}

// smallRun is the deaths per tier of the small offline runs: fewer under
// -short (check-quick runs the package with -race).
func smallRun() int64 {
	if testing.Short() {
		return 10_000
	}
	return 20_000
}

func tallyOf(ds []Death) *Tally {
	t := NewTally(true)
	for _, d := range ds {
		t.Add(d)
	}
	return t
}

// cellOf finds a judged cell by stratum monster and metric.
func cellOf(tb testing.TB, r Result, monster, metric string) Cell {
	tb.Helper()
	for _, c := range r.Cells {
		if c.Monster == monster && c.Metric == metric {
			return c
		}
	}
	tb.Fatalf("no cell %s %s in %d cells", monster, metric, len(r.Cells))
	return Cell{}
}
