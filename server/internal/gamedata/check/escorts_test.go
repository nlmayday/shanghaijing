package check

import "testing"

// P2-A18: quest/escorts (CFG-X-ESCORT). The escort NPC stands on the
// escort's map; an NPC has at most one escort and no two escorts (nor an
// escort and an ordered interaction group) share a mechanic event; giving
// up comes no sooner than waiting; a MECHANIC objective counting an
// escort's event counts every checkpoint (count = checkpoints). The
// checkpoint markers are resolved by CFG-X-MAP-REFS (x-map-ref
// markers/EVENT).

func escortFixture(t *testing.T) *fixture {
	f := newFixture(t).use("quest/escorts", "npc/npcs", "quest/objectives", "quest/interact_groups")
	f.setRows("quest/escorts", f.rows("quest/escorts")[:1])
	return f
}

func escortMechanicObjective(f *fixture, count int64) {
	o := deep(f.row("quest/objectives", 0)).(map[string]any)
	for k := range o {
		switch k {
		case "id", "display_name_key", "share_rule", "order":
		default:
			delete(o, k)
		}
	}
	o["id"], o["event_type"], o["count"] = "obj_escort", "MECHANIC", count
	o["mechanic_event_id"] = f.row("quest/escorts", 0)["mechanic_event_id"]
	f.setRows("quest/objectives", append(f.rows("quest/objectives"), o))
}

func TestEscortExamplePasses(t *testing.T) {
	f := escortFixture(t)
	escortMechanicObjective(f, int64(len(f.row("quest/escorts", 0)["checkpoint_marker_ids"].([]any))))
	mustPass(t, f.run(ExtraEscort))
}

func TestEscortNPCOnAnotherMapRejected(t *testing.T) {
	f := escortFixture(t)
	f.row("quest/escorts", 0)["map_id"] = "w02"
	mustFail(t, f.run(ExtraEscort), ExtraEscort, "npc_id", "w02")
}

func TestEscortObjectiveCountMustMatchCheckpoints(t *testing.T) {
	f := escortFixture(t)
	escortMechanicObjective(f, 1)
	mustFail(t, f.run(ExtraEscort), ExtraEscort, "obj_escort", "count")
}

func TestEscortAbandonBeforeWaitRejected(t *testing.T) {
	f := escortFixture(t)
	f.row("quest/escorts", 0)["abandon_after_ms"] = int64(1)
	mustFail(t, f.run(ExtraEscort), ExtraEscort, "abandon_after_ms")
}

func TestEscortSharedNPCOrMechanicRejected(t *testing.T) {
	f := escortFixture(t)
	second := deep(f.row("quest/escorts", 0)).(map[string]any)
	second["id"], second["escort_id"], second["mechanic_event_id"] = "esc_second", "esc_second", "mech_second"
	f.setRows("quest/escorts", append(f.rows("quest/escorts"), second))
	mustFail(t, f.run(ExtraEscort), ExtraEscort, "esc_second", "npc_id")

	f = escortFixture(t)
	f.row("quest/escorts", 0)["mechanic_event_id"] = f.row("quest/interact_groups", 0)["mechanic_event_id"]
	mustFail(t, f.run(ExtraEscort), ExtraEscort, "mechanic_event_id", "group")
}
