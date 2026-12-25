package main

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Offline defaults (07_qa/02 §6 第 2 条：常规池至少 100 万次固定种子).
const (
	DefaultDeaths  = 1_000_000
	DefaultTailCap = 20_000_000
)

// OfflineInput is the offline run: Deaths fixed-seed deaths per stratum,
// extended for tail cells up to TailCap deaths per stratum.
type OfflineInput struct {
	Seed    uint64
	Deaths  int64
	TailCap int64
	Workers int // 0: GOMAXPROCS
}

// StratumInfo is one offline stratum's run.
type StratumInfo struct {
	Stratum
	Base, Deaths int64
	// Unreached lists tail cells whose expected hits stay below MinHits
	// even at TailCap deaths (reported 样本不足).
	Unreached []string
	Elapsed   time.Duration
}

// OfflineInfo describes the offline run for the report.
type OfflineInfo struct {
	Seed    uint64
	TailCap int64
	Strata  []StratumInfo
}

// Offline drives the game server's planner for every offline stratum
// without a database: deaths 0 … n−1 of each stratum under the seed, n the
// base count or, when a cell's expected hits fall short of MinHits, the
// deaths it needs (at most TailCap). Workers split each stratum's deaths in
// fixed ranges and only add integer counts, so the tally does not depend
// on scheduling.
func Offline(env Env, in OfflineInput) (*Tally, OfflineInfo, error) {
	if in.Deaths <= 0 || in.Deaths > MaxDeaths || in.Seed > MaxSeed {
		return nil, OfflineInfo{}, fmt.Errorf("lootcheck: deaths %d (1–%d) or seed %d (≤ %d) out of range", in.Deaths, MaxDeaths, in.Seed, MaxSeed)
	}
	in.TailCap = min(max(in.TailCap, in.Deaths), MaxDeaths)
	workers := in.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	total := NewTally(false)
	info := OfflineInfo{Seed: in.Seed, TailCap: in.TailCap}
	clk := clock.System{}
	for _, s := range OfflineStrata(env) {
		b, err := baselineFor(env, s.key())
		if err != nil {
			return nil, info, err
		}
		n, unreached := tailDeaths(b, in.Deaths, in.TailCap)
		start := clk.Now()
		t, err := runStratum(env, s, in.Seed, n, workers)
		if err != nil {
			return nil, info, err
		}
		total.Merge(t)
		info.Strata = append(info.Strata, StratumInfo{Stratum: s, Base: in.Deaths, Deaths: n, Unreached: unreached,
			Elapsed: clk.Now().Sub(start)})
	}
	return total, info, nil
}

func runStratum(env Env, s Stratum, seed uint64, n int64, workers int) (*Tally, error) {
	parts := make([]*Tally, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	chunk := (n + int64(workers) - 1) / int64(workers)
	for w := range workers {
		lo, hi := int64(w)*chunk, min(int64(w+1)*chunk, n)
		parts[w] = NewTally(false)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := lo; i < hi; i++ {
				d, err := PlanDeath(env, s, seed, i)
				if err != nil {
					errs[w] = err
					return
				}
				parts[w].Add(d)
			}
		}()
	}
	wg.Wait()
	out := NewTally(false)
	for w, p := range parts {
		if errs[w] != nil {
			return nil, errs[w]
		}
		out.Merge(p)
	}
	return out, nil
}

// tailDeaths is the deaths a stratum needs so that every rate cell expects
// at least MinHits hits and misses, at least base and at most limit; cells
// that would need more than limit are returned as unreached.
func tailDeaths(b baseline, base, limit int64) (int64, []string) {
	n := base
	var unreached []string
	need := func(metric string, perDeath, p float64) {
		q := math.Min(p, 1-p)
		if q <= 0 || perDeath <= 0 {
			return
		}
		d := int64(math.Ceil(MinHits/(perDeath*q) - 1e-9))
		if d > limit {
			unreached = append(unreached, fmt.Sprintf("%s（需 %d 次死亡）", metric, d))
			return
		}
		n = max(n, d)
	}
	for _, kind := range drawKinds[:3] {
		need(metricName(kind)+".success", float64(b.RollCounts[kind]), b.Chance[kind])
	}
	equipPerDeath := float64(b.RollCounts[KindEquipment]) * b.Chance[KindEquipment]
	for _, set := range []struct {
		prefix string
		shares []share
	}{{"equip.grade.", b.Grade}, {"equip.slot.", b.Slot}, {"equip.aptitude.", b.Apt}} {
		for _, sh := range set.shares {
			need(set.prefix+sh.ID, equipPerDeath, sh.P)
		}
	}
	return n, unreached
}
