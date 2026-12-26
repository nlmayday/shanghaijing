package check

import "testing"

// P2-B21: objectives.prerequisite_objective_ids (CFG-X-OBJ-PREREQ). A
// prerequisite is an objective of every quest listing the objective, never
// the objective itself, and the prerequisites form no cycle. Objectives
// without prerequisites are not looked at.

// prereqFixture has one quest over the example objectives obj_kill,
// obj_interact and obj_choice.
func prereqFixture(t *testing.T) *fixture {
	f := newFixture(t).use("quest/objectives", "quest/quests")
	q := f.row("quest/quests", 0)
	q["objective_ids"] = []any{"obj_kill", "obj_interact", "obj_choice"}
	f.setRows("quest/quests", []map[string]any{q})
	return f
}

// objByID is the example objective row with id.
func objByID(f *fixture, id string) map[string]any {
	for _, r := range f.rows("quest/objectives") {
		if r["id"] == id {
			return r
		}
	}
	f.t.Fatalf("no objective %s", id)
	return nil
}

func TestObjectivePrereqsInTheSameQuestPass(t *testing.T) {
	f := prereqFixture(t)
	mustPass(t, f.run(ExtraObjectivePrereqs)) // no prerequisites at all
	objByID(f, "obj_choice")["prerequisite_objective_ids"] = []any{"obj_kill", "obj_interact"}
	objByID(f, "obj_interact")["prerequisite_objective_ids"] = []any{"obj_kill"}
	mustPass(t, f.run(ExtraObjectivePrereqs))
}

func TestObjectivePrereqOfAnotherQuestRejected(t *testing.T) {
	f := prereqFixture(t)
	objByID(f, "obj_choice")["prerequisite_objective_ids"] = []any{"obj_mechanic"}
	mustFail(t, f.run(ExtraObjectivePrereqs), ExtraObjectivePrereqs, "obj_choice", "obj_mechanic", "mq101")
}

func TestObjectivePrereqOnItselfRejected(t *testing.T) {
	f := prereqFixture(t)
	objByID(f, "obj_kill")["prerequisite_objective_ids"] = []any{"obj_kill"}
	mustFail(t, f.run(ExtraObjectivePrereqs), ExtraObjectivePrereqs, "obj_kill", "itself")
}

func TestObjectivePrereqCycleRejected(t *testing.T) {
	f := prereqFixture(t)
	objByID(f, "obj_kill")["prerequisite_objective_ids"] = []any{"obj_choice"}
	objByID(f, "obj_interact")["prerequisite_objective_ids"] = []any{"obj_kill"}
	objByID(f, "obj_choice")["prerequisite_objective_ids"] = []any{"obj_interact"}
	mustFail(t, f.run(ExtraObjectivePrereqs), ExtraObjectivePrereqs, "cycle")
}
