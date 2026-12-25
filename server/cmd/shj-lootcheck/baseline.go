package main

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
)

// baseline is the P0 reference of one stratum: the values shj-sim loot
// (P0-D12, P0-G06) checks its Monte Carlo against, computed by the same
// rules/loot and rules/item functions from the same configuration: draw
// counts and success chances of the tier row (10 §9), the grade pool of the
// death's source after filtering (GradePool, 10 §10.1), the slot weights
// (ExpectedEquipment), the natural aptitude scheme (07 §5) and the spirit
// stone and cultivation expectation (ExpectedYield, 11 §4).
type baseline struct {
	Tier        rloot.Tier
	Rule        string
	RollCounts  map[string]int
	Chance      map[string]float64
	Grade       []share
	Slot        []share
	Apt         []share
	StoneMean   float64
	Cultivation int64
}

// share is one outcome's theoretical probability.
type share struct {
	ID string
	P  float64
}

// baselineFor computes the baseline of a stratum; a monster outside the
// configuration's loot profiles is an error of the report.
func baselineFor(env Env, k stratumKey) (baseline, error) {
	r := env.Rules
	prof, ok := r.Profiles[r.Monsters[k.Monster]]
	if !ok {
		return baseline{}, fmt.Errorf("怪物 %s 没有掉落配置行", k.Monster)
	}
	var tp rloot.TierProfile
	for _, x := range r.Loot.Tiers {
		if x.Tier == prof.Tier {
			tp = x
		}
	}
	ev := rloot.DeathEvent{EventID: 1, MonsterID: k.Monster, Tier: prof.Tier, Node: build.Node(k.Node),
		Region: env.MapRegion[k.MapID], MapID: k.MapID, Eligible: 1}
	for range tp.EquipRolls + tp.SoulRolls {
		ev.GenEventIDs = append(ev.GenEventIDs, uint64(len(ev.GenEventIDs)+1))
	}
	b := baseline{Tier: prof.Tier, Rule: string(prof.Rule), RollCounts: map[string]int{},
		Chance: map[string]float64{KindEquipment: tp.EquipChance.Float64(), KindSoul: tp.SoulChance.Float64(),
			KindMaterial: tp.MaterialChance.Float64()}}
	// Draw counts do not depend on the random outcome: one resolution
	// gives them (souls blocked by scene rules resolve to no draw).
	res, err := rloot.ResolveDeath(r.Loot, ev, contract.PlatformStreams{})
	if err != nil {
		return baseline{}, fmt.Errorf("%s: %w", k, err)
	}
	for _, roll := range res.Rolls {
		b.RollCounts[poolKind(roll.PoolID)]++
	}
	if tp.EquipRolls > 0 {
		dist, err := rloot.GradePool(r.Loot, ev)
		if err != nil {
			return baseline{}, fmt.Errorf("%s: %w", k, err)
		}
		for i, g := range r.Loot.Grades {
			b.Grade = append(b.Grade, share{ID: string(g), P: ratio(dist.Weights, i)})
		}
	}
	b.Slot, b.Apt = slotAndAptitude(r)
	exp, err := rloot.ExpectedYield(r.Loot, prof.Tier, build.Node(k.Node), 1)
	if err != nil {
		return baseline{}, fmt.Errorf("%s: %w", k, err)
	}
	b.StoneMean, b.Cultivation = exp.SpiritStone, int64(exp.Cultivation)
	return b, nil
}

// slotAndAptitude are the slot weights (equal slots, 21 §4) and the natural
// aptitude scheme's band weights (07 §5).
func slotAndAptitude(r loot.Rules) (slots, apt []share) {
	slotW := make([]uint64, len(r.Loot.Slots))
	for i, s := range r.Loot.Slots {
		slotW[i] = s.Weight
	}
	for i, s := range r.Loot.Slots {
		slots = append(slots, share{ID: string(s.Slot), P: ratio(slotW, i)})
	}
	aptW := r.Item.AptitudeSchemes[bind.SchemeNatural]
	for i, band := range r.Item.AptitudeBands {
		apt = append(apt, share{ID: band.Band, P: ratio(aptW, i)})
	}
	return slots, apt
}

func poolKind(pool string) string {
	switch pool {
	case rloot.PoolEquipment:
		return KindEquipment
	case rloot.PoolSoul:
		return KindSoul
	case rloot.PoolMaterial:
		return KindMaterial
	case rloot.PoolStone:
		return KindStone
	}
	return pool
}

func ratio(w []uint64, i int) float64 {
	var sum uint64
	for _, x := range w {
		sum += x
	}
	if sum == 0 || i >= len(w) {
		return 0
	}
	return float64(w[i]) / float64(sum)
}
