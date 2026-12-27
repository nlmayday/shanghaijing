package world

import (
	"context"
	"log/slog"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// Discovered maps and regions (总指挥 2026-12-25; 02_requirements/09 §7
// 地图迷雾按角色永久记录, 15 §11 the world map shows the discovered regions;
// ISS-321: a map is discovered once the character entered it, and the
// start map and the main city are discovered by every character from the
// start). The B line keeps the maps entered per character
// (port.MapDiscoveries); the world carries them and the regions derived
// through world/maps.region_id in the loadout, so every WorldSnapshot
// (ENTER, RESUME, MAP_CHANGE) lists both. Reads and writes run outside the
// loops: the read before a join, the insert-if-absent on its own goroutine
// after every arrival. The loop never touches the database.

// withMap returns lo with map m added to its maps (a map without a region,
// such as a test range, adds nothing) and its regions derived again; new
// slices, sorted and deduplicated.
func (r *Runtime) withMap(lo entity.Loadout, m port.MapID) entity.Loadout {
	maps := slices.Clone(lo.Maps)
	if r.regions[m] != "" {
		maps = append(maps, string(m))
	}
	slices.Sort(maps)
	lo.Maps = slices.Compact(maps)
	regions := make([]string, 0, len(lo.Maps))
	for _, id := range lo.Maps {
		if reg := r.regions[port.MapID(id)]; reg != "" {
			regions = append(regions, reg)
		}
	}
	slices.Sort(regions)
	lo.Regions = slices.Compact(regions)
	return lo
}

// joinDiscoveries reads character c's maps entered before it joins map m
// and sets the loadout's maps and regions: the recorded ones, the default
// maps and m. Maps no longer configured are dropped. It returns the maps
// to record: m and every default map the read did not return (all of them
// after a failed read; the writes are insert-if-absent). Fog is not worth
// refusing a login: a failed read is logged and the character joins with
// m and the defaults only (the next join reads again).
func (s *Service) joinDiscoveries(ctx context.Context, c port.CharacterID, m port.MapID, a *scene.Arrival) []port.MapID {
	rt := s.deps.Runtime
	var got []port.MapID
	if s.deps.Discoveries != nil {
		var err error
		if got, err = s.deps.Discoveries.DiscoveredMaps(ctx, c); err != nil {
			s.deps.Log.Warn(ctx, "discovered maps not read", slog.Int64("character_id", int64(c)),
				slog.String("error", err.Error()))
		}
	}
	record := []port.MapID{m}
	for _, id := range rt.defaultMaps {
		if id != m && !slices.Contains(got, id) {
			record = append(record, id)
		}
	}
	lo := a.Loadout
	lo.Maps = nil
	for _, id := range slices.Concat(got, record) {
		lo = rt.withMap(lo, id)
	}
	a.Loadout = lo
	return record
}

// recordDiscovery records on its own goroutine that c entered (or knows by
// default) maps, in order (insert-if-absent, so every later entry and a
// rejoin are harmless repeats; on a first login after the table existed
// it backfills the current map). Maps without a region (test ranges) are
// not recorded. A failed write is logged; the next entry writes again.
func (s *Service) recordDiscovery(c port.CharacterID, maps ...port.MapID) {
	if s.deps.Discoveries == nil {
		return
	}
	todo := make([]port.MapID, 0, len(maps))
	for _, m := range maps {
		if s.deps.Runtime.regions[m] != "" {
			todo = append(todo, m)
		}
	}
	if len(todo) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
		defer cancel()
		for _, m := range todo {
			if err := s.deps.Discoveries.DiscoverMap(ctx, c, m); err != nil {
				s.deps.Log.Warn(ctx, "map discovery not recorded", slog.Int64("character_id", int64(c)),
					slog.String("map_id", string(m)), slog.String("error", err.Error()))
			}
		}
	}()
}

// joinWaystones reads character c's activated waystones into the loadout
// (P2-S07h), sorted. Like the fog, a failed read is logged and does not
// refuse the login: the character joins with none listed and later
// activations still reach the loop.
func (s *Service) joinWaystones(ctx context.Context, c port.CharacterID, a *scene.Arrival) {
	a.Loadout.Waystones = nil
	if s.deps.ActiveWaystones == nil {
		return
	}
	ids, err := s.deps.ActiveWaystones.ActivatedWaystones(ctx, c)
	if err != nil {
		s.deps.Log.Warn(ctx, "activated waystones not read", slog.Int64("character_id", int64(c)),
			slog.String("error", err.Error()))
		return
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	a.Loadout.Waystones = slices.Compact(ids)
}
