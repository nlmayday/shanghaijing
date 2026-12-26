package quest_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-B21: an objective may name prerequisite objectives of the same quest
// (objectives.prerequisite_objective_ids). Until every one is done the
// objective is locked: events do not move it, it is not watched, its
// choice is not offered, and events from that time are not counted later.
// The tracker sends each objective's prerequisites and its locked state.
// Fixture quests only.

// seqConfig adds q_seq: o_a and o_b (interactions) → o_k (two kills of
// mob_a) → o_c (choice on dlg_1); and q_pair: o_x → o_y (interactions).
func seqConfig() source {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable],
		with(questRow("q_seq", "SIDE", nil, "o_a", "o_b", "o_k", "o_c"), map[string]any{"accept_npc_id": "npc_lu"}),
		with(questRow("q_pair", "SIDE", nil, "o_x", "o_y"), map[string]any{"accept_npc_id": "npc_lu"}))
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow("o_a", "INTERACT", 1, 1, map[string]any{"map_id": "w01", "interact_marker_id": "m_a"}),
		objRow("o_b", "INTERACT", 1, 2, map[string]any{"map_id": "w01", "interact_marker_id": "m_b"}),
		objRow("o_k", "KILL", 2, 3, map[string]any{"monster_ids": anys("mob_a"), "requires_reward_eligibility": true,
			"prerequisite_objective_ids": anys("o_a", "o_b")}),
		objRow("o_c", "CHOICE", 1, 4, map[string]any{"dialogue_id": "dlg_1", "prerequisite_objective_ids": anys("o_k"),
			"options": []any{map[string]any{"option_id": "go", "text_key": "loc.x.go", "affects_outcome": false},
				map[string]any{"option_id": "ask", "text_key": "loc.x.ask", "affects_outcome": false}}}),
		objRow("o_x", "INTERACT", 1, 1, map[string]any{"map_id": "w01", "interact_marker_id": "m_x"}),
		objRow("o_y", "INTERACT", 1, 2, map[string]any{"map_id": "w01", "interact_marker_id": "m_y",
			"prerequisite_objective_ids": anys("o_x")}))
	return s
}

func interactEv(c int64, marker string) quest.Event {
	root := "interact:11:w01:" + marker
	return quest.Event{Character: c, Kind: quest.KindInteract, Ref: marker, MapID: "w01", RootEventID: root, At: t0}
}

func TestLockedObjectiveCountsOnlyAfterItsPrerequisites(t *testing.T) {
	v := newEnvWith(t, seqConfig())
	ok(t, v.accept(t, char, "acc-seq", "q_seq"))
	if a := v.apply(t, killEvent(char, "death-1", "mob_a")); a.Changed {
		t.Fatal("kill counted while o_k is locked")
	}
	refused(t, v.choose(t, char, "ch-early", "dlg_1", "go"), pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID)
	if !v.apply(t, interactEv(char, "m_a")).Changed {
		t.Fatal("o_a did not count")
	}
	if a := v.apply(t, killEvent(char, "death-2", "mob_a")); a.Changed {
		t.Fatal("kill counted with o_b still open")
	}
	if !v.apply(t, interactEv(char, "m_b")).Changed {
		t.Fatal("o_b did not count")
	}
	if p := v.progress(t, char, "q_seq", "o_k"); p != 0 {
		t.Fatalf("o_k progress %d after release, want 0 (earlier kills are not back-counted)", p)
	}
	if a := v.apply(t, killEvent(char, "death-1", "mob_a")); !a.Changed {
		t.Fatal("kill after release did not count") // the locked try recorded nothing under its root
	}
	v.apply(t, killEvent(char, "death-3", "mob_a"))
	if p := v.progress(t, char, "q_seq", "o_k"); p != 2 {
		t.Fatalf("o_k progress %d, want 2", p)
	}
	if v.state(t, char, "q_seq") != "ACTIVE" {
		t.Fatal("q_seq completable before the choice")
	}
	ok(t, v.choose(t, char, "ch-late", "dlg_1", "go"))
	if s := v.state(t, char, "q_seq"); s != "COMPLETABLE" {
		t.Fatalf("q_seq %s, want COMPLETABLE", s)
	}
}

// The same root event refused while locked counts once after the release;
// replayed, it counts no more.
func TestLockedObjectiveReplayAfterReleaseCountsOnce(t *testing.T) {
	v := newEnvWith(t, seqConfig())
	ok(t, v.accept(t, char, "acc-pair", "q_pair"))
	y := interactEv(char, "m_y")
	if v.apply(t, y).Changed {
		t.Fatal("o_y counted while locked")
	}
	if n := v.int(t, `SELECT count(*) FROM quest_progress_events WHERE root_event_id = $1`, y.RootEventID); n != 0 {
		t.Fatalf("%d progress events recorded for a locked objective", n)
	}
	v.apply(t, interactEv(char, "m_x"))
	if !v.apply(t, y).Changed {
		t.Fatal("o_y did not count after release")
	}
	if v.apply(t, y).Changed {
		t.Fatal("replay counted again")
	}
	if n := v.int(t, `SELECT count(*) FROM quest_progress_events WHERE root_event_id = $1`, y.RootEventID); n != 1 {
		t.Fatalf("%d progress events under the root, want 1", n)
	}
	if s := v.state(t, char, "q_pair"); s != "COMPLETABLE" {
		t.Fatalf("q_pair %s", s)
	}
}

func watching(l quest.Log, kind quest.Kind, ref string) bool {
	return slices.ContainsFunc(l.Watches, func(w quest.Watch) bool { return w.Kind == kind && w.Ref == ref })
}

func choiceOffered(l quest.Log, questID string) bool {
	return slices.ContainsFunc(l.Offers, func(o quest.Offer) bool {
		return o.Entry.GetQuestId() == questID && o.Entry.GetState() == pb.QuestState_QUEST_STATE_ACTIVE
	})
}

func (v *env) log(t *testing.T) quest.Log {
	t.Helper()
	l, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestTrackerSendsPrerequisitesAndLockedState(t *testing.T) {
	v := newEnvWith(t, seqConfig())
	ok(t, v.accept(t, char, "acc-seq", "q_seq"))
	l := v.log(t)
	if o := objectiveOf(t, l, "q_seq", "o_k"); !o.GetLocked() ||
		!slices.Equal(o.GetPrerequisiteObjectiveIds(), []string{"o_a", "o_b"}) {
		t.Fatalf("o_k %v, want locked with prerequisites o_a, o_b", o)
	}
	if o := objectiveOf(t, l, "q_seq", "o_c"); !o.GetLocked() ||
		!slices.Equal(o.GetPrerequisiteObjectiveIds(), []string{"o_k"}) {
		t.Fatalf("o_c %v", o)
	}
	if o := objectiveOf(t, l, "q_seq", "o_a"); o.GetLocked() || len(o.GetPrerequisiteObjectiveIds()) != 0 {
		t.Fatalf("o_a %v", o)
	}
	if watching(l, quest.KindKill, "mob_a") || watching(l, quest.KindChoice, "go") || !watching(l, quest.KindInteract, "m_a") {
		t.Fatalf("watches %+v: locked objectives watched or open ones not", l.Watches)
	}
	if choiceOffered(l, "q_seq") {
		t.Fatal("locked choice offered at the speaker")
	}
	v.apply(t, interactEv(char, "m_a"))
	v.apply(t, interactEv(char, "m_b"))
	l = v.log(t)
	if o := objectiveOf(t, l, "q_seq", "o_k"); o.GetLocked() {
		t.Fatalf("o_k still locked after o_a and o_b: %v", o)
	}
	if !watching(l, quest.KindKill, "mob_a") || !objectiveOf(t, l, "q_seq", "o_c").GetLocked() {
		t.Fatalf("after release: watches %+v, o_c %v", l.Watches, objectiveOf(t, l, "q_seq", "o_c"))
	}
	v.apply(t, killEvent(char, "d1", "mob_a"))
	v.apply(t, killEvent(char, "d2", "mob_a"))
	l = v.log(t)
	if objectiveOf(t, l, "q_seq", "o_c").GetLocked() || !choiceOffered(l, "q_seq") || !watching(l, quest.KindChoice, "go") {
		t.Fatal("choice not released after o_k")
	}
}

// Regression: a quest without prerequisites freezes the same spec as
// before (no prerequisite key), shows nothing locked and counts its
// objectives in any order.
func TestQuestWithoutPrerequisitesUnchanged(t *testing.T) {
	v := newEnvWith(t, seqConfig())
	ok(t, v.accept(t, char, "acc-main", "q_main"))
	spec := v.str(t, `SELECT string_agg(p.spec::text, ';') FROM quest_objective_progress p
		JOIN quest_instances i USING (quest_instance_id) WHERE i.character_id = $1 AND i.quest_id = 'q_main'`, char)
	if strings.Contains(spec, "prerequisite") {
		t.Fatalf("frozen spec %s carries prerequisites", spec)
	}
	l := v.log(t)
	for _, id := range []string{"o_choice", "o_interact"} {
		if o := objectiveOf(t, l, "q_main", id); o.GetLocked() || len(o.GetPrerequisiteObjectiveIds()) != 0 {
			t.Fatalf("%s %v", id, o)
		}
	}
	if !choiceOffered(l, "q_main") || !watching(l, quest.KindInteract, "m1") {
		t.Fatal("open objectives of q_main not offered or watched")
	}
	ok(t, v.choose(t, char, "ch", "dlg_1", "go")) // the later objective first
	v.apply(t, interactEv(char, "m1"))
	if s := v.state(t, char, "q_main"); s != "COMPLETABLE" {
		t.Fatalf("q_main %s", s)
	}
}
