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
// ISS-321: a map is discovered once the character entered it). The B line
// keeps the maps entered per character (port.MapDiscoveries); the world
// carries them and the regions derived through world/maps.region_id in the
// loadout, so every WorldSnapshot (ENTER, RESUME, MAP_CHANGE) lists both.
// Reads and writes run outside the loops: the read before a join, the
// insert-if-absent on its own goroutine after every arrival. The loop
// never touches the database.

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
// and sets the loadout's maps and regions, m's included. Maps no longer
// configured are dropped. Fog is not worth refusing a login: a failed read
// is logged and the character joins with m only (the next join reads
// again).
func (s *Service) joinDiscoveries(ctx context.Context, c port.CharacterID, m port.MapID, a *scene.Arrival) {
	rt := s.deps.Runtime
	lo := a.Loadout
	lo.Maps = nil
	if s.deps.Discoveries != nil {
		got, err := s.deps.Discoveries.DiscoveredMaps(ctx, c)
		if err != nil {
			s.deps.Log.Warn(ctx, "discovered maps not read", slog.Int64("character_id", int64(c)),
				slog.String("error", err.Error()))
		}
		for _, id := range got {
			lo = rt.withMap(lo, id)
		}
	}
	a.Loadout = rt.withMap(lo, m)
}

// recordDiscovery records on its own goroutine that c entered m (insert-
// if-absent, so every later entry and a rejoin are harmless repeats; on a
// first login after the table existed it backfills the current map). Maps
// without a region (test ranges) are not recorded. A failed write is
// logged; the next entry writes again.
func (s *Service) recordDiscovery(c port.CharacterID, m port.MapID) {
	if s.deps.Discoveries == nil || s.deps.Runtime.regions[m] == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
		defer cancel()
		if err := s.deps.Discoveries.DiscoverMap(ctx, c, m); err != nil {
			s.deps.Log.Warn(ctx, "map discovery not recorded", slog.Int64("character_id", int64(c)),
				slog.String("map_id", string(m)), slog.String("error", err.Error()))
		}
	}()
}
