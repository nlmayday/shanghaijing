package sim

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// Default sample sizes of shj-sim loot (07_qa/02 §6; P0-G06): one million
// deaths per regular pool, one million generated equipment instances and
// ten million soul eligibility samples.
const (
	DefaultLootSamples = 1_000_000
	DefaultGenSamples  = 1_000_000
	DefaultSoulSamples = 10_000_000
	genIDStride        = 64 // generation event IDs reserved per sampled death
	stratumSeedStride  = 1 << 40
)

// LootInput is what shj-sim loot reads.
type LootInput struct {
	Bundle      bind.Bundle
	Source      bind.Source // snapshot: SOUL-SLOTS-V1, SIM-FRAGMENT-V1 and cave risks of the fragment model
	Seed        uint64
	Samples     int64 // deaths per regular stratum
	GenSamples  int64 // equipment instances to generate and recheck
	SoulSamples int64 // soul eligibility samples
}

func (in LootInput) withDefaults() LootInput {
	if in.Samples <= 0 {
		in.Samples = DefaultLootSamples
	}
	if in.GenSamples <= 0 {
		in.GenSamples = DefaultGenSamples
	}
	if in.SoulSamples <= 0 {
		in.SoulSamples = DefaultSoulSamples
	}
	return in
}

// Stratum is one death snapshot class: monster tier, node, scene and luck.
type Stratum struct {
	Name string
	Ev   loot.DeathEvent
}

// Strata lists the regular pools by monster tier, realm, scene and luck:
// every tier in the field at the first node of the middle realm, normal
// monsters at the first node of every realm, normal monsters in every cave
// tier, ordinary draws at the luck cap, auto battle, and the field-event
// version of tiers whose instance version yields no natural soul.
func Strata(p loot.Params) []Stratum {
	if len(p.Realms) == 0 || len(p.Tiers) == 0 {
		return nil
	}
	region := ""
	if len(p.Regions) > 0 {
		region = p.Regions[0].Region
	}
	mid := p.Realms[len(p.Realms)/2].NodeMin
	normal := p.Tiers[0].Tier
	mk := func(name string, tier loot.Tier, node build.Node, cave string) Stratum {
		return Stratum{Name: name, Ev: loot.DeathEvent{Tier: tier, Node: node, Region: region, CaveTier: cave, Eligible: 1}}
	}
	var out []Stratum
	for _, r := range p.Realms {
		out = append(out, mk(fmt.Sprintf("%s field %s", normal, r.Realm), normal, r.NodeMin, ""))
	}
	for _, t := range p.Tiers[1:] {
		out = append(out, mk(fmt.Sprintf("%s field", t.Tier), t.Tier, mid, ""))
		if slices.Contains(p.InstanceNoSoulTiers, t.Tier) {
			s := mk(fmt.Sprintf("%s field_event", t.Tier), t.Tier, mid, "")
			s.Ev.FieldEvent = true
			out = append(out, s)
		}
	}
	for _, c := range caveTiers(p) {
		out = append(out, mk(fmt.Sprintf("%s cave %s", normal, c), normal, mid, c))
	}
	for _, t := range p.Luck.Tiers {
		s := mk(fmt.Sprintf("%s field luck %d", t, p.Luck.MaxLuck), t, mid, "")
		s.Ev.Luck = p.Luck.MaxLuck
		out = append(out, s)
	}
	if len(p.TopGradeTiers) > 0 {
		s := mk(fmt.Sprintf("%s field auto", p.TopGradeTiers[0]), p.TopGradeTiers[0], mid, "")
		s.Ev.AutoBattle = true
		out = append(out, s)
	}
	return out
}

func caveTiers(p loot.Params) []string {
	var out []string
	for _, r := range p.PoolSelect {
		if r.CaveTier != "" && !slices.Contains(out, r.CaveTier) {
			out = append(out, r.CaveTier)
		}
	}
	return out
}

// tally counts one stratum's draws.
type tally struct {
	equipRolls, equipHits, soulRolls, soulHits, matRolls, matHits int64
	equipGrades, soulGrades                                       []int64
	equipment, souls                                              int64
	stone                                                         MeanEstimate
	equipReqs                                                     []item.GenerateRequest
	soulReqs                                                      []soul.GenerateRequest
}

// runStratum samples n deaths of one stratum; death i is event seed+i.
func runStratum(p loot.Params, s Stratum, n int64, seed uint64, keepEquip, keepSoul int) (tally, error) {
	t := tally{equipGrades: make([]int64, len(p.Grades)), soulGrades: make([]int64, len(p.Grades))}
	tp, ok := tierProfile(p, s.Ev.Tier)
	if !ok {
		return t, fmt.Errorf("sim: tier %s", s.Ev.Tier)
	}
	ev := s.Ev
	gens := uint64(tp.EquipRolls + tp.SoulRolls)
	for i := range n {
		ev.EventID = seed + uint64(i)
		ev.GenEventIDs = ev.GenEventIDs[:0]
		for k := range gens {
			ev.GenEventIDs = append(ev.GenEventIDs, ev.EventID*genIDStride+k)
		}
		r, err := loot.ResolveDeath(p, ev, contract.PlatformStreams{})
		if err != nil {
			return t, fmt.Errorf("sim: %s: %w", s.Name, err)
		}
		t.add(p, r, keepEquip, keepSoul)
	}
	return t, nil
}

func tierProfile(p loot.Params, tier loot.Tier) (loot.TierProfile, bool) {
	for _, t := range p.Tiers {
		if t.Tier == tier {
			return t, true
		}
	}
	return loot.TierProfile{}, false
}

func (t *tally) add(p loot.Params, r loot.DeathResult, keepEquip, keepSoul int) {
	for _, roll := range r.Rolls {
		hit := len(roll.Path) > 0 && roll.Path[0].Result != ""
		switch roll.PoolID {
		case loot.PoolEquipment:
			t.equipRolls++
			t.equipHits += b2i(hit)
		case loot.PoolSoul:
			t.soulRolls++
			t.soulHits += b2i(hit)
		case loot.PoolMaterial:
			t.matRolls++
			t.matHits += b2i(hit)
		}
	}
	for _, e := range r.Equipment {
		t.equipment++
		if gi := slices.Index(p.Grades, e.Grade); gi >= 0 {
			t.equipGrades[gi]++
		}
		if len(t.equipReqs) < keepEquip {
			t.equipReqs = append(t.equipReqs, e)
		}
	}
	for _, s := range r.Souls {
		t.souls++
		if gi := slices.Index(p.Grades, s.Grade); gi >= 0 {
			t.soulGrades[gi]++
		}
		if len(t.soulReqs) < keepSoul {
			t.soulReqs = append(t.soulReqs, s)
		}
	}
	t.stone.Add(float64(r.SpiritStone))
}

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// stratumResult is one stratum's tally with its theory.
type stratumResult struct {
	s         Stratum
	t         tally
	equipDist loot.GradeDistribution
	soulDist  []uint64
}

// runStrata runs every stratum in parallel; each stratum has its own seed
// range, so the result does not depend on scheduling.
func runStrata(p loot.Params, strata []Stratum, in LootInput) ([]stratumResult, error) {
	out := make([]stratumResult, len(strata))
	errs := make([]error, len(strata))
	keepEquip := int(in.GenSamples)/max(len(strata), 1) + 1
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for i, s := range strata {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			seed := in.Seed*stratumSeedStride*uint64(len(strata)+1) + uint64(i+1)*stratumSeedStride
			t, err := runStratum(p, s, in.Samples, seed, keepEquip, keepEquip)
			if err != nil {
				errs[i] = err
				return
			}
			out[i] = stratumResult{s: s, t: t}
			if out[i].equipDist, err = loot.GradePool(p, s.Ev); err != nil {
				errs[i] = err
			}
			out[i].soulDist = soulWeights(p, s.Ev)
		}()
	}
	wg.Wait()
	return out, errors.Join(errs...)
}

// soulWeights is the scene's soul grade pool (08 §11.1): the rule whose
// cave tier matches, the field rule outside caves.
func soulWeights(p loot.Params, ev loot.DeathEvent) []uint64 {
	for _, r := range p.SoulPoolSelect {
		if r.CaveTier == ev.CaveTier {
			for _, q := range p.SoulQualityPools {
				if q.ID == r.Pool {
					return q.Weights
				}
			}
		}
	}
	return nil
}

func share(w []uint64, i int) float64 {
	var sum uint64
	for _, x := range w {
		sum += x
	}
	if sum == 0 || i >= len(w) {
		return 0
	}
	return float64(w[i]) / float64(sum)
}

func f64(v float64) string { return strconv.FormatFloat(v, 'g', 8, 64) }
