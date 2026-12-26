package check

// ExtraInteractGroup (P2-A19): within one map an interaction marker is in
// at most one ordered interaction group, and no two groups share a
// mechanic event (world/igroup refuses both at assembly: a step must name
// one group, and a MECHANIC objective must name one group's completion).
// The markers themselves are resolved by CFG-X-MAP-REFS (x-map-ref).
const ExtraInteractGroup = "CFG-X-INTERACT-GROUP"

const interactGroupsTable = "quest/interact_groups"

func interactGroupBatch() []Check {
	return []Check{
		{ID: ExtraInteractGroup, Title: "按顺序交互组：同一张图的交互点最多属于一个组，两组不共用 mechanic_event_id",
			Level: LevelBlocking, Domains: []string{"quest"}, Run: checkInteractGroups, Extra: true},
	}
}

func checkInteractGroups(c *Context) []Finding {
	markerOwner := map[[2]string]string{}
	mechOwner := map[string]string{}
	var out []Finding
	for _, r := range c.rows(interactGroupsTable) {
		id, mapID := rowID(r), str(r.Data, "map_id")
		if mech := str(r.Data, "mechanic_event_id"); mech != "" {
			if other, dup := mechOwner[mech]; dup {
				out = append(out, fail(ExtraInteractGroup, r, "/mechanic_event_id",
					"mechanic_event_id %s is also the event of group %s", mech, other))
			} else {
				mechOwner[mech] = id
			}
		}
		for _, m := range strs(list(r.Data, "marker_ids")) {
			k := [2]string{mapID, m}
			if other, dup := markerOwner[k]; dup {
				out = append(out, fail(ExtraInteractGroup, r, "/marker_ids",
					"marker %s of %s is also in group %s", m, mapID, other))
				continue
			}
			markerOwner[k] = id
		}
	}
	return out
}
