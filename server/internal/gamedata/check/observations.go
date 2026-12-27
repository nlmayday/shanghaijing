package check

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// ExtraObservation (P2-A21): quest/observations rows the world can run.
// Two observations never share a mechanic event (a completed hold is one
// event); every listed monster is a monster template; a personal unit
// serving a MECHANIC event (quest/personal_units) is observable: some
// observation has that event and lists the unit's template, otherwise
// nothing could ever complete it (03_content/08 §2 SQ105).
const ExtraObservation = "CFG-X-OBSERVATION"

const observationsTable = "quest/observations"

func observationBatch() []Check {
	return []Check{
		{ID: ExtraObservation, Title: "持续观察：机制事件不重复、怪物是模板、MECHANIC 个人任务单位有对应观察",
			Level: LevelBlocking, Domains: []string{"quest", "monster"}, Run: checkObservations, Extra: true},
	}
}

func checkObservations(c *Context) []Finding {
	known := map[string]bool{}
	for _, r := range c.rows("monster/monster_templates") {
		known[rowID(r)] = true
	}
	var out []Finding
	byMechanic := map[string][]string{}
	for _, r := range c.rows(observationsTable) {
		mech := str(r.Data, "mechanic_event_id")
		if _, dup := byMechanic[mech]; dup {
			out = append(out, fail(ExtraObservation, r, "/mechanic_event_id",
				"mechanic_event_id %s already belongs to another observation", mech))
		}
		monsters := strs(list(r.Data, "monster_ids"))
		byMechanic[mech] = append(byMechanic[mech], monsters...)
		for _, m := range monsters {
			if !known[m] {
				out = append(out, fail(ExtraObservation, r, "/monster_ids", "monster %s is not a monster template", m))
			}
		}
	}
	for _, r := range c.rows(personalUnitsTable) {
		out = append(out, observableUnit(r, byMechanic)...)
	}
	return out
}

// observableUnit checks a MECHANIC personal unit has an observation of its
// event listing its template.
func observableUnit(r gamedata.Row, byMechanic map[string][]string) []Finding {
	if str(r.Data, "objective_event_type") != "MECHANIC" {
		return nil
	}
	ref, m := str(r.Data, "objective_ref"), str(r.Data, "monster_id")
	if !slices.Contains(byMechanic[ref], m) {
		return []Finding{fail(ExtraObservation, r, "/objective_ref",
			"no observation of mechanic_event_id %s lists the unit's monster %s", ref, m)}
	}
	return nil
}
