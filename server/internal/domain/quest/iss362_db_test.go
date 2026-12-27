package quest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// ISS-362 (总指挥 2026-12-27): the log the world holds lists the entry
// triggers of the character's TRIGGERABLE quests, so a map loop can tell
// from memory whether entering a landmark should reach the book. Fixture
// shaped like SQ107 (its real rows come with P2-D18): fx_sq107 after
// fx_mq103, accepted on entering lm_qh_duanwei.

func sq107Config() source {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable],
		questRow("fx_mq103", "MAIN", nil, "o_fx_mq103"),
		with(questRow("fx_sq107", "SIDE", []string{"fx_mq103"}, "o_fx_sq107"),
			map[string]any{"accept_trigger_landmark_id": "lm_qh_duanwei", "accept_sources": anys("LANDMARK_ENTER")}))
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow("o_fx_mq103", "VISIT", 1, 1, map[string]any{"landmark_id": "lm_qh_duanwei"}),
		objRow("o_fx_sq107", "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_fx_sq107"}))
	return s
}

func triggers(t *testing.T, v *env, c int64) []quest.Watch {
	t.Helper()
	l, err := v.book.Log(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	return l.Triggers
}

func TestLogListsTheTriggersOfTriggerableQuests(t *testing.T) {
	v := newEnvWith(t, sq107Config())
	duanwei := quest.Watch{Kind: quest.KindVisitLandmark, Ref: "lm_qh_duanwei"}
	if got := triggers(t, v, char); slices.Contains(got, duanwei) {
		t.Fatalf("triggers %+v before fx_mq103 is completed", got)
	}
	v.complete(t, char, "fx_mq103")
	if got := triggers(t, v, char); !slices.Contains(got, duanwei) {
		t.Fatalf("triggers %+v after fx_mq103, want 断尾石", got)
	}
	v.discover(t, char, "lm_qh_duanwei")
	if !v.enter(t, char, "lm_qh_duanwei") || v.state(t, char, "fx_sq107") != "ACTIVE" {
		t.Fatalf("entry: fx_sq107 %q", v.state(t, char, "fx_sq107"))
	}
	if got := triggers(t, v, char); slices.Contains(got, duanwei) {
		t.Fatalf("triggers %+v after the accept", got)
	}
	ok(t, v.abandon(t, char, "x1", "fx_sq107"))
	if got := triggers(t, v, char); !slices.Contains(got, duanwei) {
		t.Fatalf("triggers %+v after the abandon, want 断尾石 again", got)
	}
}
