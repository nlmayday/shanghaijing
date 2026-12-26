package check

import "github.com/nlmayday/shanghaijing/server/internal/gamedata"

// ExtraEscort (P2-A18): quest/escorts rows the world can run and the
// quest book can count. The escort NPC stands on the escort's map; an NPC
// has at most one escort; no two escorts, nor an escort and an ordered
// interaction group, share a mechanic event; abandon_after_ms is not
// before wait_after_ms; a MECHANIC objective counting an escort's event
// counts each checkpoint (count = the checkpoints: one fact per
// checkpoint). The checkpoint markers are resolved by CFG-X-MAP-REFS.
const ExtraEscort = "CFG-X-ESCORT"

const escortsTable = "quest/escorts"

func escortBatch() []Check {
	return []Check{
		{ID: ExtraEscort, Title: "护送：NPC 站在本图、一名 NPC 一行、机制事件不共用、放弃不早于等待、计数目标 count 等于检查点数",
			Level: LevelBlocking, Domains: []string{"quest", "npc"}, Run: checkEscorts, Extra: true},
	}
}

func checkEscorts(c *Context) []Finding {
	npcMap := map[string]string{}
	for _, r := range c.rows("npc/npcs") {
		npcMap[str(r.Data, "npc_id")] = str(r.Data, "map_id")
	}
	groupMechs := map[string]string{}
	for _, r := range c.rows(interactGroupsTable) {
		groupMechs[str(r.Data, "mechanic_event_id")] = rowID(r)
	}
	checkpoints := map[string]int64{}
	npcOwner, mechOwner := map[string]string{}, map[string]string{}
	var out []Finding
	for _, r := range c.rows(escortsTable) {
		out = append(out, escortRow(r, npcMap, groupMechs, npcOwner, mechOwner)...)
		checkpoints[str(r.Data, "mechanic_event_id")] = int64(len(list(r.Data, "checkpoint_marker_ids")))
	}
	for _, r := range c.rows("quest/objectives") {
		if str(r.Data, "event_type") != "MECHANIC" {
			continue
		}
		want, ok := checkpoints[str(r.Data, "mechanic_event_id")]
		if got, _ := intv(r.Data, "count"); ok && got != want {
			out = append(out, fail(ExtraEscort, r, "/count",
				"MECHANIC objective counts escort event %s with count %d, the escort has %d checkpoints",
				str(r.Data, "mechanic_event_id"), got, want))
		}
	}
	return out
}

func escortRow(r gamedata.Row, npcMap, groupMechs, npcOwner, mechOwner map[string]string) []Finding {
	var out []Finding
	id, npc, mech := rowID(r), str(r.Data, "npc_id"), str(r.Data, "mechanic_event_id")
	if m, ok := npcMap[npc]; ok && m != str(r.Data, "map_id") {
		out = append(out, fail(ExtraEscort, r, "/npc_id", "NPC %s stands on %s, the escort is on %s", npc, m,
			str(r.Data, "map_id")))
	}
	if other, dup := npcOwner[npc]; dup {
		out = append(out, fail(ExtraEscort, r, "/npc_id", "NPC %s is also the NPC of escort %s", npc, other))
	} else {
		npcOwner[npc] = id
	}
	if other, dup := mechOwner[mech]; dup {
		out = append(out, fail(ExtraEscort, r, "/mechanic_event_id", "mechanic_event_id %s is also the event of escort %s",
			mech, other))
	} else {
		mechOwner[mech] = id
	}
	if g, dup := groupMechs[mech]; dup {
		out = append(out, fail(ExtraEscort, r, "/mechanic_event_id",
			"mechanic_event_id %s is also the event of ordered interaction group %s", mech, g))
	}
	wait, _ := intv(r.Data, "wait_after_ms")
	if abandon, _ := intv(r.Data, "abandon_after_ms"); abandon < wait {
		out = append(out, fail(ExtraEscort, r, "/abandon_after_ms", "abandon_after_ms %d is before wait_after_ms %d",
			abandon, wait))
	}
	return out
}
