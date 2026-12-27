package check

import "testing"

// P2-A21: quest/observations (CFG-X-OBSERVATION). Two observations never
// share a mechanic event; every listed monster is a monster template; a
// personal unit serving a MECHANIC event is observable: some observation
// has that event and lists the unit's template (otherwise nothing could
// ever complete it).

func observationFixture(t *testing.T) *fixture {
	f := personalFixture(t).use("quest/observations")
	return f
}

func TestObservationExamplePasses(t *testing.T) {
	mustPass(t, observationFixture(t).run(ExtraObservation))
}

func TestObservationMechanicUnique(t *testing.T) {
	f := observationFixture(t)
	dup := deep(f.row("quest/observations", 0)).(map[string]any)
	dup["id"], dup["observation_id"] = "obs_dup", "obs_dup"
	f.setRows("quest/observations", append(f.rows("quest/observations"), dup))
	mustFail(t, f.run(ExtraObservation), ExtraObservation, "mechanic_event_id", "obs_dup")
}

func TestObservationMonstersAreTemplates(t *testing.T) {
	f := observationFixture(t)
	f.row("quest/observations", 0)["monster_ids"] = []any{"qq_example_weak_guard", "no_such_monster"}
	mustFail(t, f.run(ExtraObservation), ExtraObservation, "monster_ids", "no_such_monster")
}

func TestMechanicPersonalUnitIsObservable(t *testing.T) {
	f := observationFixture(t)
	f.row("quest/observations", 0)["monster_ids"] = []any{"qingqiu_fox_normal"}
	mustFail(t, f.run(ExtraObservation), ExtraObservation, "objective_ref", "pu_example_fox_echo")

	f = observationFixture(t)
	f.row("quest/observations", 0)["mechanic_event_id"] = "mech_other"
	mustFail(t, f.run(ExtraObservation), ExtraObservation, "objective_ref", "mech_example_watch_echo")
}
