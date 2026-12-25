package check

import (
	"strings"
	"testing"
)

// CFG-X-QUEST-NPC-SERVICE: a quest's accept and submit NPC offers a QUEST
// service, or the world's NPC precheck (world/npc need.go) rejects every
// accept, submit and dialogue choice there as out of reach.

func questNPCFixture(t *testing.T, svcType string) *fixture {
	f := newFixture(t).use("quest/quests", "npc/npcs", "npc/shops")
	svc := deep(f.row("npc/shops", 0)).(map[string]any)
	for _, k := range []string{"purchase_undo_window_ms_ref", "tier_source", "route_ids"} {
		delete(svc, k)
	}
	svc["id"], svc["service_id"], svc["type"] = "svc_qq_guard_quest", "svc_qq_guard_quest", svcType
	svc["state_requirements"] = []any{"ALIVE"}
	f.setRows("npc/shops", append(f.rows("npc/shops"), svc))
	f.row("npc/npcs", 0)["service_ids"] = []any{"svc_potion_shop", "svc_qq_guard_quest"}
	return f
}

func TestQuestNPCWithQuestServicePasses(t *testing.T) {
	mustPass(t, questNPCFixture(t, "QUEST").run(ExtraQuestNPCService))
}

func TestQuestNPCWithoutQuestServiceRejected(t *testing.T) {
	fs := questNPCFixture(t, "SHOP").run(ExtraQuestNPCService)
	mustFail(t, fs, ExtraQuestNPCService, "mq101", "accept_npc_id", "npc_qq_guard", "QUEST")
	mustFail(t, fs, ExtraQuestNPCService, "mq101", "submit_npc_id", "npc_qq_guard", "QUEST")
}

func TestQuestNPCWithNoServicesRejected(t *testing.T) {
	f := questNPCFixture(t, "QUEST")
	f.row("npc/npcs", 0)["service_ids"] = []any{}
	mustFail(t, f.run(ExtraQuestNPCService), ExtraQuestNPCService, "mq101", "submit_npc_id", "npc_qq_guard")
}

func TestQuestSubmitNPCCheckedSeparately(t *testing.T) {
	f := questNPCFixture(t, "QUEST")
	other := deep(f.row("npc/npcs", 0)).(map[string]any)
	other["id"], other["npc_id"], other["service_ids"] = "npc_qq_elder", "npc_qq_elder", []any{}
	f.setRows("npc/npcs", append(f.rows("npc/npcs"), other))
	f.row("quest/quests", 0)["submit_npc_id"] = "npc_qq_elder"
	fs := f.run(ExtraQuestNPCService)
	mustFail(t, fs, ExtraQuestNPCService, "mq101", "submit_npc_id", "npc_qq_elder")
	for _, x := range fs {
		if x.Blocking && strings.Contains(x.String(), "accept_npc_id") {
			t.Fatalf("accept NPC has a QUEST service, got %s", x)
		}
	}
}
