package quest_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// P2-B20: binding reads the landmark prerequisites and the accept trigger;
// a triggered quest is accepted only by its trigger (no accept NPC) and
// names one trigger.

func TestBindRulesReadsLandmarkPrerequisitesAndTriggers(t *testing.T) {
	r := bindTest(t, triggerConfig())
	g, _ := r.Quest("q_gate")
	a, _ := r.Quest("q_auto")
	reg, _ := r.Quest("q_reg")
	if !slices.Equal(g.PrereqLandmarks, []string{"lm_fox"}) || g.TriggerLandmark != "" {
		t.Fatalf("q_gate %+v", g)
	}
	if a.TriggerLandmark != "lm_stone" || a.TriggerRegion != "" || reg.TriggerRegion != "r9" {
		t.Fatalf("triggers %q %q %q", a.TriggerLandmark, a.TriggerRegion, reg.TriggerRegion)
	}
	if got := r.TriggeredBy(quest.KindVisitLandmark, "lm_stone"); !slices.Equal(got, []string{"q_auto"}) {
		t.Fatalf("triggered by lm_stone: %v", got)
	}
	if got := r.TriggeredBy(quest.KindVisitRegion, "r9"); !slices.Equal(got, []string{"q_reg"}) {
		t.Fatalf("triggered by r9: %v", got)
	}
	if got := r.TriggeredBy(quest.KindKill, "lm_stone"); len(got) != 0 {
		t.Fatalf("triggered by a kill: %v", got)
	}
}

func TestBindRefusesBadAcceptTriggers(t *testing.T) {
	cases := map[string]map[string]any{
		"trigger and NPC": {"accept_trigger_landmark_id": "lm_x", "accept_npc_id": "npc_lu"},
		"two triggers":    {"accept_trigger_landmark_id": "lm_x", "accept_trigger_region_id": "r1"},
	}
	for name, extra := range cases {
		s := testConfig()
		s[quest.QuestsTable] = append(s[quest.QuestsTable], with(questRow("q_t", "SIDE", nil, "o_mech"), extra))
		if _, err := quest.BindRules(s); err == nil {
			t.Errorf("%s: bound", name)
		}
	}
}
