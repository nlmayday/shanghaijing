package check

// ExtraQuestTrigger (P2-B20): quests.accept_trigger_landmark_id and
// accept_trigger_region_id. A quest names at most one trigger, and a
// triggered quest has no accept_npc_id: only entering the landmark or
// region accepts it (the quest domain's binding says the same).
const ExtraQuestTrigger = "CFG-X-QUEST-TRIGGER"

func questTriggerBatch() []Check {
	return []Check{
		{ID: ExtraQuestTrigger, Title: "任务接取触发：最多一个地标或区域触发，有触发的任务不配接取 NPC",
			Level: LevelBlocking, Domains: []string{"quest"}, Run: checkQuestTriggers, Extra: true},
	}
}

func checkQuestTriggers(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("quest/quests") {
		lm, region := str(r.Data, "accept_trigger_landmark_id"), str(r.Data, "accept_trigger_region_id")
		if lm == "" && region == "" {
			continue
		}
		if lm != "" && region != "" {
			out = append(out, fail(ExtraQuestTrigger, r, "/accept_trigger_region_id",
				"quest %s names both a landmark (%s) and a region (%s) accept trigger", rowID(r), lm, region))
		}
		if npc := str(r.Data, "accept_npc_id"); npc != "" {
			out = append(out, fail(ExtraQuestTrigger, r, "/accept_npc_id",
				"quest %s has an accept trigger and accept NPC %s: a triggered quest is accepted only by its trigger",
				rowID(r), npc))
		}
	}
	return out
}
