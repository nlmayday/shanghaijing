package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// soulSource is a Poisson stream of natural soul drops (10 §9, §10.2;
// 08 §11): kills × soul rolls × chance ÷ shared-pool players, the scene's
// grade pool and the source's species (loot.SpeciesPool).
type soulSource struct {
	rate    float64
	grades  []uint64
	species []int
}

// soulWorld is the soul condition of a band (23 §3): beside the natal soul
// (bao from jindan, 08 §10; reselectable among three species, so it never
// blocks distinctness) SoulOthers souls of distinct species, SoulBao bao or
// better counting the natal one, SoulXian of them wild xian. Synthesis
// 3→1 fan→ling→bao of one species is free of cost here (08 §12); team
// bosses' instance versions yield no soul. Function loops are not judged.
type soulWorld struct {
	own, market []soulSource
	ownRate     float64
	mktRate     float64
	species     int
	bao, xian   int
	cb          condBand
}

func newSoulWorld(w *gradWorld, cb condBand) (soulWorld, error) {
	sw := soulWorld{cb: cb, bao: slices.Index(w.p.Grades, "bao"), xian: slices.Index(w.p.Grades, "xian")}
	if sw.bao < 0 || sw.xian < 0 {
		return sw, fmt.Errorf("sim: grades lack bao or xian")
	}
	rr, err := econRealm(w.in.Econ, w.tg.Realm)
	if err != nil {
		return sw, err
	}
	ids := map[string]int{}
	for _, tier := range []loot.Tier{"NORMAL", "ELITE", "CAVE_BOSS", "REGION_BOSS"} {
		rate := w.killRate(tier)
		tp, ok := tierProfile(w.p, tier)
		if rate == 0 || !ok {
			continue
		}
		ms := monstersIn(w.p, tier, rr)
		for _, m := range ms {
			ev := w.deathEvent(m, rr.FirstNode, false)
			src, err := w.soulSourceOf(ev, ids)
			if err != nil {
				return sw, err
			}
			src.rate = rate / float64(len(ms)) * float64(tp.SoulRolls) * tp.SoulChance.Float64() / w.players(tp)
			sw.own = append(sw.own, src)
			sw.ownRate += src.rate
		}
	}
	fill := bpsF(w.sc.TradeBPS) * bpsF(w.sc.MarketFillBPS)
	for _, s := range sw.own {
		s.rate *= fill
		sw.market = append(sw.market, s)
		sw.mktRate += s.rate
	}
	sw.species = len(ids)
	return sw, nil
}

func (w *gradWorld) soulSourceOf(ev loot.DeathEvent, ids map[string]int) (soulSource, error) {
	var src soulSource
	for _, r := range w.p.SoulPoolSelect {
		if r.CaveTier == ev.CaveTier {
			for _, q := range w.p.SoulQualityPools {
				if q.ID == r.Pool {
					src.grades = q.Weights
				}
			}
			break
		}
	}
	if src.grades == nil {
		return src, fmt.Errorf("sim: no soul pool for cave %q", ev.CaveTier)
	}
	sp, err := loot.SpeciesPool(w.p, ev)
	if err != nil {
		return src, err
	}
	for _, s := range sp {
		id, ok := ids[string(s.Species)]
		if !ok {
			id = len(ids)
			ids[string(s.Species)] = id
		}
		src.species = append(src.species, id)
	}
	return src, nil
}

// soulChar is one character's souls by species.
type soulChar struct {
	wild, best []int // best wild grade, best grade from any source (−1 none)
	fan, ling  []int // synthesis stock
}

// simulate returns the hour the soul condition holds (+Inf past the cap).
func (sw soulWorld) simulate(r *rng.Source, trader bool, capH float64) float64 {
	if sw.cb.SoulOthers == 0 {
		return 0
	}
	n := sw.species
	sc := soulChar{wild: make([]int, n), best: make([]int, n), fan: make([]int, n), ling: make([]int, n)}
	for i := range n {
		sc.wild[i], sc.best[i] = -1, -1
	}
	total := sw.ownRate
	if trader {
		total += sw.mktRate
	}
	if total <= 0 {
		return inf
	}
	for t := 0.0; ; {
		t += -math.Log(1-r.Float64()) / total
		if t > capH {
			return inf
		}
		src := sw.pick(r.Float64()*total, trader)
		g, _ := r.WeightedPick(src.grades)
		sc.gain(src.species[r.IntN(len(src.species))], g, sw.bao)
		if sw.holds(sc) {
			return t
		}
	}
}

func (sw soulWorld) pick(x float64, trader bool) soulSource {
	if x < sw.ownRate || !trader {
		return sw.own[pickSoul(sw.own, x)]
	}
	return sw.market[pickSoul(sw.market, x-sw.ownRate)]
}

func pickSoul(ss []soulSource, x float64) int {
	for i, s := range ss {
		if x < s.rate {
			return i
		}
		x -= s.rate
	}
	return len(ss) - 1
}

// gain adds a wild soul and runs the synthesis it allows.
func (sc *soulChar) gain(s, g, bao int) {
	sc.wild[s], sc.best[s] = max(sc.wild[s], g), max(sc.best[s], g)
	switch g {
	case 0:
		if sc.fan[s]++; sc.fan[s] == 3 {
			sc.fan[s] = 0
			sc.ling[s]++
			sc.best[s] = max(sc.best[s], 1)
		}
	case 1:
		sc.ling[s]++
	}
	if sc.ling[s] >= 3 {
		sc.ling[s] -= 3
		sc.best[s] = max(sc.best[s], bao)
	}
}

// holds checks two (SoulOthers ≤ 2) distinct species against the counts.
func (sw soulWorld) holds(sc soulChar) bool {
	needBao := max(sw.cb.SoulBao-1, 0)
	for a := range sc.best {
		for b := range sc.best {
			if (sw.cb.SoulOthers > 1 && a == b) || (sw.cb.SoulOthers == 1 && b != a) || sc.best[a] < 0 || sc.best[b] < 0 {
				continue
			}
			bao := btoi(sc.best[a] >= sw.bao)
			if a != b {
				bao += btoi(sc.best[b] >= sw.bao)
			}
			xian := btoi(sc.wild[a] >= sw.xian || sc.wild[b] >= sw.xian)
			if bao >= needBao && xian >= sw.cb.SoulXian {
				return true
			}
		}
	}
	return false
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
