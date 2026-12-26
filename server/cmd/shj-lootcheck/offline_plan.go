package main

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
)

// gameServerPlanner is the game server's kill settlement planner, written
// exactly as world/lootbind.go lootPlanner (unexported there): the default
// strategies (FIRST_HIT) plus the boss CONTRIBUTION strategy. The test
// TestPlannerMatchesGameServer keeps the two bodies identical.
func gameServerPlanner(rules loot.Rules) loot.Planner {
	return loot.NewPlanner(rules).WithAttributors(loot.DefaultAttributors().With(loot.ContributionAttributor{}))
}

// offlineTiers are the tiers of the offline run (P2-D10; the A12b request
// of 2026-12-26 adds the region boss).
var offlineTiers = []rloot.Tier{"NORMAL", "RARE", "ELITE", "REGION_BOSS"}

// The offline fighters. FIRST_HIT deaths: FighterA holds the effective
// first hit, FighterB also fought but owns nothing. CONTRIBUTION deaths:
// FighterA and FighterB qualify (damage 7400 : 2500), LastHitter only adds
// the last 1% and stays below the qualification threshold (10 §7).
const (
	FighterA   = int64(1001)
	FighterB   = int64(1002)
	LastHitter = int64(1003)
)

const (
	offlineKilledAt = int64(1_800_000_000_000) // fixed kill time, absolute ms
	idsPerDeath     = 64                       // IDs reserved per death (drops, items, generation events)
	seedShift       = 36                       // death ID = seed<<36 | (stratum+1)<<30 | (i+1)
	stratumShift    = 30
	// MaxSeed and MaxDeaths keep every ID positive in an int64.
	MaxSeed   = 1<<20 - 1
	MaxDeaths = 1<<stratumShift - 1
)

// Stratum is one offline death class: a configured monster of a tier at
// the node the world spawns it at (Env.SpawnNodes), on the first map of its
// region.
type Stratum struct {
	Index   int
	Tier    rloot.Tier
	Monster string
	Profile string
	Rule    lootplan.AttributionRule
	Node    int
	MapID   string
	Region  string
}

func (s Stratum) key() stratumKey {
	return stratumKey{Monster: s.Monster, Node: s.Node, MapID: s.MapID}
}

// OfflineStrata picks, per offline tier, the first monster of the loot
// configuration with that tier, a loot profile and a map in its region.
func OfflineStrata(env Env) []Stratum {
	var out []Stratum
	for _, tier := range offlineTiers {
		for _, m := range env.Rules.Loot.Monsters {
			prof, ok := env.Rules.Profiles[env.Rules.Monsters[m.ID]]
			mapID := env.mapOf(m.Region)
			if m.Tier != tier || !ok || mapID == "" {
				continue
			}
			out = append(out, Stratum{Index: len(out), Tier: tier, Monster: m.ID, Profile: prof.ID, Rule: prof.Rule,
				Node: int(env.spawnNode(m.ID, m.NodeMin)), MapID: mapID, Region: m.Region})
			break
		}
	}
	return out
}

func deathID(seed uint64, s Stratum, i int64) lootplan.DeathEventID {
	return lootplan.DeathEventID(seed<<seedShift | uint64(s.Index+1)<<stratumShift | uint64(i+1))
}

// PlanDeath plans death i of stratum s under seed through the game
// server's planner, freezing it as the map loop does (loot.Freeze; boss
// contribution through loot.FreezeContribution), and returns it as the
// check reads it. Boss deaths are also planned with FighterA alone to
// check the shared pool does not grow with the qualified.
func PlanDeath(env Env, s Stratum, seed uint64, i int64) (Death, error) {
	if seed > MaxSeed || i < 0 || i >= MaxDeaths {
		return Death{}, fmt.Errorf("lootcheck: seed %d or death %d out of range", seed, i)
	}
	ev := deathID(seed, s, i)
	e, err := engagement(env, s, ev, false)
	if err != nil {
		return Death{}, err
	}
	p, err := planOf(env, e)
	if err != nil {
		return Death{}, err
	}
	d := deathOf(s, p)
	if s.Rule != lootplan.RuleContribution {
		return d, nil
	}
	solo, err := engagement(env, s, ev, true)
	if err != nil {
		return Death{}, err
	}
	sp, err := planOf(env, solo)
	if err != nil {
		return Death{}, err
	}
	one := deathOf(s, sp)
	d.PoolChecked = true
	d.PoolMismatch = one.Stone != d.Stone || one.Cultivation != d.Cultivation || len(sp.Drops) != len(p.Drops) ||
		!slices.EqualFunc(sp.Drops, p.Drops, sameDrop)
	return d, nil
}

func sameDrop(a, b lootplan.Drop) bool {
	return a.DrawSeq == b.DrawSeq && a.Item.TemplateID == b.Item.TemplateID && a.Item.Amount == b.Item.Amount
}

func planOf(env Env, e loot.Engagement) (lootplan.Plan, error) {
	d, err := loot.Freeze(env.Rules, e, id.NewSequence(int64(e.Death)*idsPerDeath+1))
	if err != nil {
		return lootplan.Plan{}, fmt.Errorf("lootcheck: freeze %s: %w", e.Death, err)
	}
	p, err := env.Planner.Plan(d)
	if err != nil {
		return lootplan.Plan{}, fmt.Errorf("lootcheck: plan: %w", err)
	}
	return p, nil
}

func engagement(env Env, s Stratum, ev lootplan.DeathEventID, solo bool) (loot.Engagement, error) {
	e := loot.Engagement{Death: ev, KilledAtUnixMs: offlineKilledAt,
		Source: lootplan.Source{MapID: s.MapID, MapInstance: s.MapID + "#1", Region: s.Region, MonsterTemplateID: s.Monster,
			MonsterEntityID: 1, LootProfileID: s.Profile, Node: s.Node, PosXMM: 1000, PosYMM: 1000}}
	part := func(c, damage, first int64) lootplan.Participant {
		return lootplan.Participant{CharacterID: c, FirstActionUnixMs: offlineKilledAt - first,
			LastActionUnixMs: offlineKilledAt, Damage: damage}
	}
	if s.Rule != lootplan.RuleContribution {
		e.FirstHit = lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: FighterA}
		e.Participants = []lootplan.Participant{part(FighterA, 100, 5000), part(FighterB, 900, 3000)}
		return e, nil
	}
	cp, ok := env.Rules.ContributionOf(s.Monster)
	if !ok {
		return e, fmt.Errorf("lootcheck: %s has no contribution rule", s.Monster)
	}
	e.FirstHit = lootplan.Owner{Kind: lootplan.OwnerNone}
	parts := []lootplan.Participant{part(FighterA, 7400, 60_000)}
	if !solo {
		parts = append(parts, part(FighterB, 2500, 50_000), part(LastHitter, 100, 1000))
	}
	e.Participants = loot.FreezeContribution(cp, parts)
	return e, nil
}

// deathOf turns a plan into the record the check reads. Every grant is
// settled with source class NATURAL (asset/loot sourceNatural), so the
// classes are the drops' and NATURAL.
func deathOf(s Stratum, p lootplan.Plan) Death {
	d := Death{Event: p.DeathEvent.String(), Monster: s.Monster, Node: s.Node, MapID: s.MapID, ConfigHash: p.ConfigHash,
		Classes: []string{classNatural}, Eligible: slices.Clone(p.Attribution.Eligible)}
	if p.Attribution.Rule == lootplan.RuleContribution {
		d.Weights = map[int64]int64{}
		for _, q := range p.Attribution.Participants {
			if slices.Contains(d.Eligible, q.CharacterID) {
				d.Weights[q.CharacterID] = q.ContributionBPS
			}
		}
	}
	drops := map[int64]lootplan.Drop{}
	for _, x := range p.Drops {
		drops[x.DropID] = x
		if !slices.Contains(d.Classes, x.Item.Source.Class) {
			d.Classes = append(d.Classes, x.Item.Source.Class)
		}
		if x.Owner.Kind == lootplan.OwnerCharacter {
			d.Receivers = append(d.Receivers, x.Owner.CharacterID)
		}
	}
	slices.Sort(d.Classes)
	for _, g := range p.Grants {
		d.Receivers = append(d.Receivers, g.CharacterID)
		d.Stone += g.SpiritStone
		d.Cultivation += g.Cultivation
	}
	for _, r := range p.Rolls {
		roll := Roll{Kind: string(r.Kind), Hit: len(r.Roll.Path) > 0 && r.Roll.Path[0].Result != "",
			Recipient: r.RecipientCharacterID}
		if x, ok := drops[r.DropID]; ok && r.DropID != 0 && x.Equipment != nil {
			roll.Equipment = &Equip{Grade: x.Equipment.QualityID, Slot: x.Equipment.SlotID, Aptitude: x.Equipment.AptitudeBandID}
		}
		d.Rolls = append(d.Rolls, roll)
	}
	return d
}
