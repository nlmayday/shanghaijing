package main

import (
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// ch1Side is one side quest as configured (quest/quests type SIDE): the
// bot fills realm gates with them (ISS-343). Nothing here names a quest;
// what the bot does follows the objective rows and the server's fields.
type ch1Side struct {
	id, acceptNPC, submitNPC string
	requiredNode             uint32
	prereqs                  []string
	// landmarks are prerequisite_landmark_ids (P2-B20): discovered first.
	landmarks []string
	// trigger is accept_trigger_landmark_id: no accept NPC, walking into
	// the landmark accepts the quest (P2-B20, edge-triggered ISS-362).
	trigger    string
	objectives []string
}

// ch1Group is an ordered interaction group (quest/interact_groups,
// P2-A19), keyed by its mechanic event.
type ch1Group struct {
	id      string
	markers []string
}

// ch1Personal is a personal quest unit (quest/personal_units, P2-A20).
type ch1Personal struct {
	monster    string
	center     geom.Pt
	radiusMm   int64
	event, ref string // objective_event_type and objective_ref
}

// ch1Observe is a hold-to-observe row (quest/observations, P2-A21).
type ch1Observe struct {
	monsters []string
	rangeMm  int64
}

// ch1Landmark is a landmark of this map (world/landmarks): its marker
// center and discover radius.
type ch1Landmark struct {
	center   geom.Pt
	radiusMm int64
}

func (d *ch1Data) sideQuest(id string) (ch1Side, bool) {
	for _, q := range d.side {
		if q.id == id {
			return q, true
		}
	}
	return ch1Side{}, false
}

// bindSideData reads the side quests and the tables their objectives use
// (on map mapID); d.markers and d.npcPos are already bound.
func bindSideData(d *ch1Data, rows func(string) []gamedata.Row, mapID string) {
	d.landmarks, d.groups, d.observe = map[string]ch1Landmark{}, map[string]ch1Group{}, map[string]ch1Observe{}
	d.speakers, d.escortMech = map[string]string{}, map[string]bool{}
	d.personal, d.side = nil, nil
	for _, r := range rows("world/landmarks") {
		if mk, ok := d.markers[str(r.Data["marker_id"])]; ok && str(r.Data["map_id"]) == mapID {
			d.landmarks[str(r.Data["landmark_id"])] = ch1Landmark{center: mk.Center, radiusMm: metresMm(r.Data["discover_radius_m"])}
		}
	}
	for _, r := range rows("quest/interact_groups") {
		if str(r.Data["map_id"]) == mapID {
			d.groups[str(r.Data["mechanic_event_id"])] = ch1Group{id: str(r.Data["group_id"]), markers: strs(r.Data["marker_ids"])}
		}
	}
	for _, r := range rows("quest/personal_units") {
		mk, ok := d.markers[str(r.Data["trigger_marker_id"])]
		if !ok || str(r.Data["map_id"]) != mapID {
			continue
		}
		d.personal = append(d.personal, ch1Personal{monster: str(r.Data["monster_id"]), center: mk.Center,
			radiusMm: metresMm(r.Data["trigger_radius_m"]), event: str(r.Data["objective_event_type"]), ref: str(r.Data["objective_ref"])})
	}
	for _, r := range rows("quest/observations") {
		d.observe[str(r.Data["mechanic_event_id"])] = ch1Observe{monsters: strs(r.Data["monster_ids"]), rangeMm: metresMm(r.Data["range_m"])}
	}
	for _, r := range rows("quest/escorts") {
		d.escortMech[str(r.Data["mechanic_event_id"])] = true
	}
	for _, r := range rows("eco/currencies") {
		if str(r.Data["currency_id"]) == spiritStone {
			d.stoneWallet = str(r.Data["id"])
		}
	}
	for _, r := range rows("quest/dialogue_refs") {
		d.speakers[str(r.Data["id"])] = str(r.Data["speaker_npc_id"])
	}
	for _, r := range rows("quest/quests") {
		if str(r.Data["type"]) != "SIDE" || str(r.Data["status"]) == "inactive" {
			continue
		}
		n, _ := toInt(r.Data["required_node"])
		d.side = append(d.side, ch1Side{id: str(r.Data["quest_id"]), acceptNPC: str(r.Data["accept_npc_id"]),
			submitNPC: str(r.Data["submit_npc_id"]), requiredNode: uint32(n), prereqs: strs(r.Data["prerequisites"]),
			landmarks: strs(r.Data["prerequisite_landmark_ids"]), trigger: str(r.Data["accept_trigger_landmark_id"]),
			objectives: strs(r.Data["objective_ids"])})
	}
}

// bindMonsterHomes notes, per monster template, the first spawn circle of
// this map that holds it: where to look for a wild observation target.
func bindMonsterHomes(d *ch1Data, rows func(string) []gamedata.Row, m *mapdata.Map) {
	d.monsterHome = map[string]geom.Pt{}
	circles := map[string]geom.Pt{}
	for _, c := range m.SpawnCircles() {
		circles[c.ID] = c.Center
	}
	for _, r := range rows("world/spawn_groups") {
		if str(r.Data["map_id"]) != m.ID() {
			continue
		}
		for _, p := range strs(r.Data["points"]) {
			at, ok := circles[p]
			if !ok {
				continue
			}
			for _, t := range strs(r.Data["monster_pool"]) {
				if _, seen := d.monsterHome[t]; !seen {
					d.monsterHome[t] = at
				}
			}
		}
	}
}

// personalFor is the personal unit whose objective is (event, ref).
func (d *ch1Data) personalFor(event, ref string) (ch1Personal, bool) {
	for _, p := range d.personal {
		if p.event == event && p.ref == ref {
			return p, true
		}
	}
	return ch1Personal{}, false
}

// sideSupported: the quest can be taken on this map (an accept NPC that
// stands here or a trigger landmark here) and the bot can do every one of
// its objectives. Escorts (SQ101) and unknown kinds are skipped.
func (d *ch1Data) sideSupported(q ch1Side) bool {
	if q.trigger != "" {
		if _, ok := d.landmarks[q.trigger]; !ok {
			return false
		}
	} else if _, ok := d.npcPos[q.acceptNPC]; !ok {
		return false
	}
	for _, lm := range q.landmarks {
		if _, ok := d.landmarks[lm]; !ok {
			return false
		}
	}
	for _, id := range q.objectives {
		if !d.objectiveSupported(q, id) {
			return false
		}
	}
	return true
}

func (d *ch1Data) objectiveSupported(q ch1Side, id string) bool {
	o, ok := d.objectives[id]
	if !ok {
		return false
	}
	switch o.kind {
	case objChoice, objInteract, objKill, objVisit:
		return true
	case objMechanic:
		return d.mechanicSupported(q, o.mechanic)
	}
	return false
}

// mechanicSupported: an ordered group, an observation, or (not an escort)
// a fight mechanic of a quest that has a kill objective (heavy-hit dodge).
func (d *ch1Data) mechanicSupported(q ch1Side, mech string) bool {
	if _, ok := d.groups[mech]; ok {
		return true
	}
	if _, ok := d.observe[mech]; ok {
		return true
	}
	if d.escortMech[mech] {
		return false
	}
	if _, ok := d.personalFor(objMechanic, mech); ok {
		return false // a personal unit's mechanic without an observation row
	}
	for _, id := range q.objectives {
		if d.objectives[id].kind == objKill {
			return true
		}
	}
	return false
}
