package quest_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// P2-B19: a dialogue screen may carry a faction-view explanation
// (dialogue_refs.faction_views; 03_content/11 §7.2 V01 青冥, V02 镇岳,
// V03 百草, V04 万灵). The player is sent only their own faction's line,
// chosen by the character's class_id; the quest log lists all of them;
// "listen to my faction's line" is a CHOICE objective on the screen's one
// fixed confirm option. A screen missing a class's line fails to bind
// (03_content/11 §7.1 末段). Fixture quests only.

// factionClasses are the four classes in V order with each faction's
// envoy and line.
var factionClasses = []struct{ class, speaker, text string }{
	{"qmj", "npc_qm", "loc.dialogue.fv.v01"},
	{"zyw", "npc_zy", "loc.dialogue.fv.v02"},
	{"bcd", "npc_bc", "loc.dialogue.fv.v03"},
	{"wly", "npc_wl", "loc.dialogue.fv.v04"},
}

func factionViews(skip string) []any {
	var out []any
	for _, f := range factionClasses {
		if f.class == skip {
			continue
		}
		out = append(out, map[string]any{"class_id": f.class, "speaker_npc_id": f.speaker, "text_key": f.text})
	}
	return out
}

// factionConfig adds the classes, the faction-view screen dlg_fv (anchor
// npc_lu, one confirm option "heard") and q_fv whose only objective o_fv
// is listening on it; skip leaves that class's line out.
func factionConfig(skip string) source {
	s := testConfig()
	for _, f := range factionClasses {
		s[quest.ClassesTable] = append(s[quest.ClassesTable], map[string]any{"id": f.class, "class_id": f.class})
	}
	s[quest.DialoguesTable] = append(s[quest.DialoguesTable], map[string]any{"id": "dlg_fv",
		"speaker_npc_id": "npc_lu", "text_key": "loc.dialogue.fv.v01", "next_dialogue_id": nil, "skippable": true,
		"voice_key": nil, "faction_views": factionViews(skip), "choices": []any{map[string]any{"option_id": "heard",
			"text_key": "loc.x.heard", "affects_outcome": false, "next_dialogue_id": nil}}})
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow("o_fv", "CHOICE", 1, 1, map[string]any{"dialogue_id": "dlg_fv", "options": []any{
			map[string]any{"option_id": "heard", "text_key": "loc.x.heard", "affects_outcome": false}}}))
	s[quest.QuestsTable] = append(s[quest.QuestsTable],
		with(questRow("q_fv", "SIDE", nil, "o_fv"), map[string]any{"accept_npc_id": "npc_lu"}))
	return s
}

func TestFactionViewSendsOnlyTheCharactersLine(t *testing.T) {
	r := bindTest(t, factionConfig(""))
	for _, f := range factionClasses {
		v := r.DialogueFor("dlg_fv", f.class)
		if len(v.GetLines()) != 1 {
			t.Fatalf("%s: %d lines, want the one screen", f.class, len(v.GetLines()))
		}
		l := v.GetLines()[0]
		if l.GetFactionClassId() != f.class || l.GetTextKey() != f.text || l.GetSpeakerNpcId() != f.speaker {
			t.Fatalf("%s: line %v, want %s by %s", f.class, l, f.text, f.speaker)
		}
		if len(l.GetOptions()) != 1 || l.GetOptions()[0].GetOptionId() != "heard" ||
			l.GetOptions()[0].GetAffectsOutcome() {
			t.Fatalf("%s: options %v, want the one confirm option", f.class, l.GetOptions())
		}
	}
	if l := r.DialogueFor("dlg_1", "zyw").GetLines()[0]; l.GetFactionClassId() != "" || l.GetTextKey() != "loc.dialogue.d1" {
		t.Fatalf("plain screen changed by the class: %v", l)
	}
}

func TestFactionViewMissingAClassFailsToBind(t *testing.T) {
	for _, f := range factionClasses {
		_, err := quest.BindRules(factionConfig(f.class))
		if err == nil || !strings.Contains(err.Error(), f.class) || !strings.Contains(err.Error(), "dlg_fv") {
			t.Fatalf("without %s: err %v, want a binding error naming dlg_fv and %s", f.class, err, f.class)
		}
	}
	s := factionConfig("")
	for _, row := range s[quest.DialoguesTable] {
		if row["id"] == "dlg_fv" {
			row["faction_views"] = append(factionViews(""), map[string]any{"class_id": "zyw",
				"speaker_npc_id": "npc_zy", "text_key": "loc.dialogue.fv.v05"})
		}
	}
	if _, err := quest.BindRules(s); err == nil || !strings.Contains(err.Error(), "zyw") {
		t.Fatalf("a class twice: err %v", err)
	}
}

// The screen is a confirmation, not a choice (不设选择键): exactly one
// option, not affecting the outcome.
func TestFactionViewScreenHasOneConfirmOption(t *testing.T) {
	s := factionConfig("")
	for _, row := range s[quest.DialoguesTable] {
		if row["id"] == "dlg_fv" {
			row["choices"] = append(row["choices"].([]any), map[string]any{"option_id": "other",
				"text_key": "loc.x.other", "affects_outcome": false, "next_dialogue_id": nil})
		}
	}
	if _, err := quest.BindRules(s); err == nil || !strings.Contains(err.Error(), "dlg_fv") {
		t.Fatalf("two options: err %v", err)
	}
}
