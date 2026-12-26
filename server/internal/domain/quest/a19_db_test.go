package quest_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// P2-A19: an ordered interaction group's completion reaches the book as a
// MECHANIC fact whose root is fixed per character, map and group
// (world.interactEvent "igroup:<character>:<map>:<group>"). A replayed or
// retried completion is the same root: committed once, the objective
// moves once, the second Apply changes nothing. Fixture quest only.
func TestOrderedGroupCompletionCountsOncePerRoot(t *testing.T) {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable],
		with(questRow("q_lamps", "SIDE", nil, "o_lamps", "o_lamps_talk"), map[string]any{"accept_npc_id": "npc_lu",
			"submit_npc_id": "npc_lu"}))
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow("o_lamps", "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_lamps_lit"}),
		objRow("o_lamps_talk", "MECHANIC", 1, 2, map[string]any{"mechanic_event_id": "mech_lamps_talk"}))
	v := newEnvWith(t, s)
	ok(t, v.accept(t, char, "acc-1", "q_lamps"))
	ev := quest.Event{Character: char, Kind: quest.KindMechanic, Ref: "mech_lamps_lit",
		RootEventID: "igroup:11:w01:grp_lamps", RequestID: "igroup:11:w01:grp_lamps"}
	if a := v.apply(t, ev); !a.Changed {
		t.Fatal("first completion changed nothing")
	}
	if a := v.apply(t, ev); a.Changed {
		t.Fatal("replayed completion counted again")
	}
	if n := v.int(t, `SELECT count(*) FROM quest_progress_events WHERE root_event_id = $1`, ev.RootEventID); n != 1 {
		t.Fatalf("%d progress events under the root", n)
	}
	if p := v.int(t, `SELECT p.progress FROM quest_objective_progress p JOIN quest_instances i USING (quest_instance_id)
		WHERE i.character_id = $1 AND p.objective_id = 'o_lamps'`, char); p != 1 {
		t.Fatalf("o_lamps progress %d", p)
	}
}
