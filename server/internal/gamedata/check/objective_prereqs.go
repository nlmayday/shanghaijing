package check

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// ExtraObjectivePrereqs (P2-B21): objectives.prerequisite_objective_ids
// order the objectives of one quest. Each prerequisite is an objective of
// every quest that lists the objective, never the objective itself, and
// the prerequisites form no cycle (otherwise the objective could never
// count).
const ExtraObjectivePrereqs = "CFG-X-OBJ-PREREQ"

const objectivesTable = "quest/objectives"

func objectivePrereqBatch() []Check {
	return []Check{
		{ID: ExtraObjectivePrereqs, Title: "任务目标前置：同一任务内的目标、不引用自己、不成环",
			Level: LevelBlocking, Domains: []string{"quest"}, Run: checkObjectivePrereqs, Extra: true},
	}
}

func checkObjectivePrereqs(c *Context) []Finding {
	pre := map[string][]string{}
	rows := map[string]gamedata.Row{}
	var out []Finding
	for _, r := range c.rows(objectivesTable) {
		id := rowID(r)
		ps := list(r.Data, "prerequisite_objective_ids")
		if len(ps) == 0 {
			continue
		}
		rows[id] = r
		for _, p := range ps {
			s, _ := p.(string)
			if s == id {
				out = append(out, fail(ExtraObjectivePrereqs, r, "/prerequisite_objective_ids",
					"objective %s names itself as a prerequisite", id))
				continue
			}
			pre[id] = append(pre[id], s)
		}
	}
	if len(rows) == 0 {
		return out
	}
	for _, q := range c.rows("quest/quests") {
		var objs []string
		for _, o := range list(q.Data, "objective_ids") {
			s, _ := o.(string)
			objs = append(objs, s)
		}
		for _, o := range objs {
			for _, p := range pre[o] {
				if !slices.Contains(objs, p) {
					out = append(out, fail(ExtraObjectivePrereqs, rows[o], "/prerequisite_objective_ids",
						"objective %s: prerequisite %s is not an objective of quest %s", o, p, rowID(q)))
				}
			}
		}
	}
	return append(out, prereqCycles(pre, rows)...)
}

// prereqCycles reports each objective found on a prerequisite cycle by
// depth-first search, once.
func prereqCycles(pre map[string][]string, rows map[string]gamedata.Row) []Finding {
	const (
		visiting = 1
		done     = 2
	)
	mark := map[string]int{}
	var out []Finding
	var visit func(id string)
	visit = func(id string) {
		mark[id] = visiting
		for _, p := range pre[id] {
			switch mark[p] {
			case visiting:
				out = append(out, fail(ExtraObjectivePrereqs, rows[id], "/prerequisite_objective_ids",
					"objective %s: prerequisite cycle through %s", id, p))
			case 0:
				visit(p)
			}
		}
		mark[id] = done
	}
	ids := make([]string, 0, len(rows))
	for id := range rows {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if mark[id] == 0 {
			visit(id)
		}
	}
	return out
}
