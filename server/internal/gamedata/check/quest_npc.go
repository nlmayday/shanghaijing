package check

import "slices"

// ExtraQuestNPCService: every quest's accept and submit NPC lists a service of
// type QUEST. The world gates quest accept, submit and dialogue choice on a
// QUEST service in reach (world/npc need.go), so a quest NPC without one can
// never be talked to about the quest.
const ExtraQuestNPCService = "CFG-X-QUEST-NPC-SERVICE"

const serviceTypeQuest = "QUEST"

func questNPCBatch() []Check {
	return []Check{
		{ID: ExtraQuestNPCService, Title: "任务的接取 NPC（accept_npc_id）与交付 NPC（submit_npc_id）必须挂有 QUEST 类型的服务，否则接取、交付、对白选择在 NPC 前置检查处被拒",
			Level: LevelBlocking, Domains: []string{"quest", "npc"}, Run: checkQuestNPCServices, Extra: true},
	}
}

func checkQuestNPCServices(c *Context) []Finding {
	questSvc := map[string]bool{}
	for _, s := range c.rows("npc/shops") {
		if str(s.Data, "type") == serviceTypeQuest {
			questSvc[str(s.Data, "service_id")] = true
			questSvc[rowID(s)] = true
		}
	}
	npcs := map[string][]string{}
	for _, n := range c.rows("npc/npcs") {
		svcs := strs(list(n.Data, "service_ids"))
		npcs[rowID(n)] = svcs
		npcs[str(n.Data, "npc_id")] = svcs
	}
	var out []Finding
	for _, q := range c.rows("quest/quests") {
		for _, field := range []string{"accept_npc_id", "submit_npc_id"} {
			id := str(q.Data, field)
			if id == "" {
				continue
			}
			svcs, ok := npcs[id]
			if !ok {
				continue // CFG-CHK-001 reports the dangling reference
			}
			if !slices.ContainsFunc(svcs, func(s string) bool { return questSvc[s] }) {
				out = append(out, fail(ExtraQuestNPCService, q, "/"+field,
					"%s %s has no %s service (service_ids %v)", field, id, serviceTypeQuest, svcs))
			}
		}
	}
	return out
}
