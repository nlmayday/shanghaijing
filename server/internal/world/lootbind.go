package world

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// lootProfilesTable is the table whose presence turns kill settlement on.
const lootProfilesTable = "loot/loot_profiles"

// bindLoot binds the kill settlement planner (P2-A12a; the regions come
// from bindRegions). A configuration with loot profiles must
// bind completely: a missing value fails the assembly, never a number in
// code. One without loot profiles runs no kill settlement.
func (r *Runtime) bindLoot(src bind.Source, _ Options) error {
	if !slices.Contains(src.Tables(), lootProfilesTable) {
		return nil
	}
	rules, err := loot.RulesFrom(src)
	if err != nil {
		return fmt.Errorf("kill settlement: %w", err)
	}
	r.loot = &rules
	return nil
}

// bindRegions reads every active world/maps row's region_id, with or
// without loot profiles: kill settlement and discovery (discovery.go)
// both read it. It then settles the default discovered maps (the start
// map and the hub map, each only with a region; ISS-321).
func (r *Runtime) bindRegions(src bind.Source, _ Options) error {
	r.regions = map[port.MapID]string{}
	for _, row := range src.ActiveRows(mapsTable) {
		id, _ := row["map_id"].(string)
		region, _ := row["region_id"].(string)
		r.regions[port.MapID(id)] = region
	}
	r.defaultMaps = nil
	for _, m := range []port.MapID{r.spawnMap, r.hubMap} {
		if r.regions[m] != "" && !slices.Contains(r.defaultMaps, m) {
			r.defaultMaps = append(r.defaultMaps, m)
		}
	}
	slices.Sort(r.defaultMaps)
	return nil
}

// lootBook is a new kill settlement book for an open map's scene, nil when
// the runtime has no loot rules or the service no ID source.
func (r *Runtime) lootBook(ids loot.IDSource) *loot.Book {
	if r.loot == nil || ids == nil {
		return nil
	}
	return loot.NewBook(lootPlanner(*r.loot), ids, int64(r.handoffWait)).WithOutcomeWait(int64(r.outcomeWait))
}

// lootPlanner is the game server's kill settlement planner: the default
// strategies (FIRST_HIT) plus the boss CONTRIBUTION strategy (P2-A12b;
// CONTRACT.md §6).
func lootPlanner(rules loot.Rules) loot.Planner {
	return loot.NewPlanner(rules).WithAttributors(loot.DefaultAttributors().With(loot.ContributionAttributor{}))
}
