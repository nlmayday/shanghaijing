package main

import (
	"slices"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// Configuration the objective targets read (P2-S07f).
const (
	landmarksTable   = "world/landmarks"
	spawnGroupsTable = "world/spawn_groups"
	npcsTable        = "npc/npcs"
)

// rowSource is the part of the configuration snapshot the locator reads.
type rowSource interface {
	ActiveRows(table string) []map[string]any
}

// pool is a spawn pool with the centre of its points.
type pool struct {
	mapID    string
	monsters []string
	x, y     int64
}

// objectiveLocator places quest objectives on the loaded maps (P2-S07f):
//   - INTERACT: the objective's marker (on its map_id, else the first map
//     in ID order that has it);
//   - VISIT: the landmark's marker (world/landmarks map_id, marker_id);
//   - KILL: the centre (mean of the point circle centres) of a spawn pool
//     holding one of the target monsters, on the objective's map_id when
//     it has one; among several, the one nearest the quest's accept NPC
//     stand (on the NPC's map), otherwise the first in configuration order;
//   - anything else: no position.
type objectiveLocator struct {
	maps      mapLandings
	ids       []string // map IDs in order
	landmarks map[string][2]string
	npcs      map[string][2]string
	pools     []pool
}

func newObjectiveLocator(src rowSource, maps mapLandings) objectiveLocator {
	l := objectiveLocator{maps: maps, landmarks: map[string][2]string{}, npcs: map[string][2]string{}}
	for id := range maps {
		l.ids = append(l.ids, id)
	}
	sort.Strings(l.ids)
	for _, row := range src.ActiveRows(landmarksTable) {
		id, marker := rowStr(row, "landmark_id"), rowStr(row, "marker_id")
		if marker == "" {
			marker = id
		}
		l.landmarks[id] = [2]string{rowStr(row, "map_id"), marker}
	}
	for _, row := range src.ActiveRows(npcsTable) {
		l.npcs[rowStr(row, "npc_id")] = [2]string{rowStr(row, "map_id"), rowStr(row, "stand_marker_id")}
	}
	for _, row := range src.ActiveRows(spawnGroupsTable) {
		if p, ok := l.poolOf(row); ok {
			l.pools = append(l.pools, p)
		}
	}
	return l
}

// poolOf is a spawn pool row on a loaded map with the centre of its known
// points; false when the map is not loaded or no point is known.
func (l objectiveLocator) poolOf(row map[string]any) (pool, bool) {
	p := pool{mapID: rowStr(row, "map_id"), monsters: rowStrs(row, "monster_pool")}
	m, ok := l.maps[p.mapID]
	if !ok {
		return pool{}, false
	}
	var n int64
	for _, id := range rowStrs(row, "points") {
		if c, ok := m.SpawnCircle(id); ok {
			p.x, p.y, n = p.x+c.Center.X, p.y+c.Center.Y, n+1
		}
	}
	if n == 0 {
		return pool{}, false
	}
	p.x, p.y = p.x/n, p.y/n
	return p, true
}

// locate implements quest.Locate.
func (l objectiveLocator) locate(o quest.Objective, q quest.Quest) (string, int64, int64, bool) {
	switch o.EventType {
	case quest.TypeInteract:
		return l.marker(o.Spec.MapID, o.Spec.MarkerID)
	case quest.TypeVisit:
		lm, ok := l.landmarks[o.Spec.LandmarkID]
		if !ok {
			return "", 0, 0, false
		}
		return l.marker(lm[0], lm[1])
	case quest.TypeKill:
		return l.killTarget(o, q)
	}
	return "", 0, 0, false
}

// marker is marker id's position on mapID, or on the first map having it
// when mapID is empty.
func (l objectiveLocator) marker(mapID, id string) (string, int64, int64, bool) {
	if id == "" {
		return "", 0, 0, false
	}
	for _, mid := range l.ids {
		if mapID != "" && mid != mapID {
			continue
		}
		if mk, ok := l.maps[mid].Marker(id); ok {
			return mid, mk.Center.X, mk.Center.Y, true
		}
	}
	return "", 0, 0, false
}

func (l objectiveLocator) killTarget(o quest.Objective, q quest.Quest) (string, int64, int64, bool) {
	var cands []pool
	for _, p := range l.pools {
		if (o.Spec.MapID == "" || p.mapID == o.Spec.MapID) && holdsAny(p.monsters, o.Spec.MonsterIDs) {
			cands = append(cands, p)
		}
	}
	if len(cands) == 0 {
		return "", 0, 0, false
	}
	best := cands[0]
	if gm, gx, gy, ok := l.npcStand(q.AcceptNPC); ok {
		bestD := int64(-1)
		for _, p := range cands {
			if p.mapID != gm {
				continue
			}
			if d := (p.x-gx)*(p.x-gx) + (p.y-gy)*(p.y-gy); bestD < 0 || d < bestD {
				best, bestD = p, d
			}
		}
	}
	return best.mapID, best.x, best.y, true
}

// npcStand is the NPC's stand position (npc/npcs map_id, stand_marker_id): the
// accept NPC for KILL targets, the submit NPC for QuestTrack (P2-S07f 补).
func (l objectiveLocator) npcStand(npc string) (string, int64, int64, bool) {
	n, ok := l.npcs[npc]
	if !ok || n[1] == "" {
		return "", 0, 0, false
	}
	return l.marker(n[0], n[1])
}

func holdsAny(pool, want []string) bool {
	for _, w := range want {
		if slices.Contains(pool, w) {
			return true
		}
	}
	return false
}

func rowStr(row map[string]any, key string) string {
	s, _ := row[key].(string)
	return s
}

func rowStrs(row map[string]any, key string) []string {
	list, _ := row[key].([]any)
	out := make([]string, 0, len(list))
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
