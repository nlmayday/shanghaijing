package scene

import (
	"context"
	"log/slog"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Arrivals clear of blockers (dev host 2026-12-17: p1-jia saved 1.6 mm
// above blocker blk_sh_2 of town01). Where a login, map change, respawn or
// recall would put a player inside a blocker or closer than its body
// radius (Config.BodyRadius) to a blocker edge, it stands on the nearest
// clear point instead (mapdata.NearestClear, a bounded deterministic
// search); with none within reach, on the map's spawn point. Each move is
// logged as a structured warning. Only joins and placements run it.

// Snap reasons in the warning.
const (
	snapLogin     = "login"
	snapMapChange = "map_change"
	snapRespawn   = "respawn"
	snapRecall    = "recall"
)

type spawnPoints interface{ SpawnPoints() []mapdata.Spot }

// clearPoint is where a player arriving at p stands, and false when
// neither p nor a point near it is clear (the caller picks a spawn point).
// Without a body radius or clearance on the terrain, only standability is
// checked.
func (s *Scene) clearPoint(p geom.Pt) (geom.Pt, bool) {
	cl, ok := s.terrain.(mapdata.Clearer)
	if !ok || s.cfg.BodyRadius <= 0 {
		return p, s.terrain.Standable(p)
	}
	return mapdata.NearestClear(cl, p, s.cfg.BodyRadius)
}

// standAt is clearPoint with the fallback: spawn when it names a point,
// else the map's first spawn point, else the respawn point nearest to p,
// else p unchanged. A moved arrival is logged for character c.
func (s *Scene) standAt(c port.CharacterID, p geom.Pt, spawn mapdata.Spot, reason string) geom.Pt {
	q, _ := s.standAtSpot(c, p, spawn, reason)
	return q
}

// standAtSpot is standAt that also names the spot it fell back to (""
// when p or a point near it was clear).
func (s *Scene) standAtSpot(c port.CharacterID, p geom.Pt, spawn mapdata.Spot, reason string) (geom.Pt, string) {
	q, ok := s.clearPoint(p)
	id := ""
	if !ok {
		sp := s.fallbackSpawn(p, spawn)
		q, id = sp.Center, sp.ID
	}
	if q != p {
		s.snapWarn(c, p, q, reason, ok)
	}
	return q, id
}

func (s *Scene) fallbackSpawn(p geom.Pt, spawn mapdata.Spot) mapdata.Spot {
	if spawn.ID != "" {
		return spawn
	}
	if sp, ok := s.terrain.(spawnPoints); ok {
		if list := sp.SpawnPoints(); len(list) > 0 {
			return list[0]
		}
	}
	if sp, ok := s.nearestRespawn(p); ok {
		return sp
	}
	return mapdata.Spot{Center: p}
}

func (s *Scene) snapWarn(c port.CharacterID, from, to geom.Pt, reason string, near bool) {
	if s.cfg.Log == nil {
		return
	}
	msg := "world: arrival moved clear of blockers"
	if !near {
		msg = "world: arrival has no clear point nearby; moved to the spawn point"
	}
	s.cfg.Log.Warn(context.Background(), msg, slog.Int64("character_id", int64(c)), slog.String("map_id", s.cfg.MapID),
		slog.String("from", posText(from)), slog.String("to", posText(to)), slog.String("reason", reason),
		slog.Int64("body_radius_mm", s.cfg.BodyRadius))
}
