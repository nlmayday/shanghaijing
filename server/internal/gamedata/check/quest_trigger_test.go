package check

import "testing"

// P2-B20: quests.accept_trigger_landmark_id / accept_trigger_region_id
// (CFG-X-QUEST-TRIGGER). At most one trigger, and a triggered quest has no
// accept NPC (only its trigger accepts it). Quests without a trigger are
// not looked at.

func triggerFixture(t *testing.T) (*fixture, map[string]any) {
	f := newFixture(t).use("quest/quests")
	q := f.row("quest/quests", 0)
	q["accept_npc_id"] = nil
	f.setRows("quest/quests", []map[string]any{q})
	return f, q
}

func TestQuestTriggerPasses(t *testing.T) {
	f, q := triggerFixture(t)
	mustPass(t, f.run(ExtraQuestTrigger))
	q["accept_trigger_landmark_id"] = "lm_x"
	f.setRows("quest/quests", []map[string]any{q})
	mustPass(t, f.run(ExtraQuestTrigger))
}

func TestQuestTriggerWithNPCRejected(t *testing.T) {
	f, q := triggerFixture(t)
	q["accept_trigger_region_id"] = "r1"
	q["accept_npc_id"] = "npc_x"
	f.setRows("quest/quests", []map[string]any{q})
	mustFail(t, f.run(ExtraQuestTrigger), ExtraQuestTrigger, "npc_x")
}

func TestQuestTwoTriggersRejected(t *testing.T) {
	f, q := triggerFixture(t)
	q["accept_trigger_landmark_id"] = "lm_x"
	q["accept_trigger_region_id"] = "r1"
	f.setRows("quest/quests", []map[string]any{q})
	mustFail(t, f.run(ExtraQuestTrigger), ExtraQuestTrigger, "both")
}
