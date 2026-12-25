package quest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// limitsKey keeps the limits parameter set in a source: one row of key → value.
const limitsKey = "param:" + quest.LimitsParamSet

// ParamSet serves the limits parameter set from the limitsKey row.
func (s source) ParamSet(id string) (gamedata.ParamSet, bool) {
	rows := s["param:"+id]
	if len(rows) == 0 {
		return gamedata.ParamSet{}, false
	}
	ps := gamedata.ParamSet{ID: id, Params: map[string]gamedata.Param{}}
	for k, v := range rows[0] {
		typ := "_count"
		if _, list := v.([]any); list {
			typ = "_ids"
		}
		ps.Params[k] = gamedata.Param{Type: typ, Value: v}
	}
	return ps, true
}

// limits is the limits of 14 §3 as configured in data/config/quest/params.
func limits() map[string]any {
	return map[string]any{"cap.tutorial": int64(1), "cap.main": int64(1), "cap.side": int64(5),
		"cap.weekly_region": int64(1), "cap.bounty": int64(3), "cap.trial": int64(1), "cap.guild": int64(2),
		"cap.ranger": int64(2), "cap.manhunt": int64(1), "hud_pin_max": int64(8), "map_nav_max": int64(3),
		"hud_pin_priority_type_ids": anys("TUTORIAL", "MAIN")}
}

// source is a configuration with only the quest tables.
type source map[string][]map[string]any

func (s source) ActiveRows(table string) []map[string]any {
	out := make([]map[string]any, 0, len(s[table]))
	for _, r := range s[table] {
		cp := map[string]any{}
		for k, v := range r {
			cp[k] = v
		}
		out = append(out, cp)
	}
	return out
}

func anys(ss ...string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

func questRow(id, typ string, prereqs []string, objectives ...string) map[string]any {
	return map[string]any{"id": id, "quest_id": id, "version": int64(1), "content_version": int64(1), "type": typ,
		"display_name_key": "loc.quest." + id + ".name", "prerequisites": anys(prereqs...),
		"objective_ids": anys(objectives...), "reward_bundle_id": nil, "accept_sources": anys("AUTO")}
}

func with(row, extra map[string]any) map[string]any {
	for k, v := range extra {
		row[k] = v
	}
	return row
}

func objRow(id, typ string, count int64, order int64, extra map[string]any) map[string]any {
	r := map[string]any{"id": id, "display_name_key": "loc.quest.obj." + id, "event_type": typ, "count": count,
		"share_rule": "PERSONAL", "order": order, "content_version": int64(1)}
	for k, v := range extra {
		r[k] = v
	}
	return r
}

// testConfig has one quest per implemented objective type and a chain.
func testConfig() source {
	return source{
		quest.QuestsTable: {
			questRow("q_kill", "SIDE", nil, "o_kill", "o_lm"),
			with(questRow("q_main", "MAIN", nil, "o_choice", "o_interact"), map[string]any{
				"reward_bundle_id": "rb_main", "accept_npc_id": "npc_lu", "accept_dialogue_id": "dlg_0"}),
			with(questRow("q_after", "SIDE", []string{"q_main"}, "o_collect"), map[string]any{
				"accept_npc_id": "npc_lu", "submit_npc_id": "npc_lu"}),
			questRow("q_mech", "SIDE", nil, "o_mech", "o_region"),
		},
		quest.ObjectivesTable: {
			objRow("o_kill", "KILL", 3, 1, map[string]any{"monster_ids": anys("mob_a", "mob_b"),
				"requires_reward_eligibility": true}),
			objRow("o_lm", "VISIT", 1, 2, map[string]any{"landmark_id": "lm_a"}),
			objRow("o_choice", "CHOICE", 1, 1, map[string]any{"dialogue_id": "dlg_1", "options": []any{
				map[string]any{"option_id": "go", "text_key": "loc.x.go", "affects_outcome": false},
				map[string]any{"option_id": "ask", "text_key": "loc.x.ask", "affects_outcome": false}}}),
			objRow("o_interact", "INTERACT", 1, 2, map[string]any{"map_id": "w01", "interact_marker_id": "m1"}),
			objRow("o_collect", "COLLECT", 2, 1, map[string]any{"item_id": "it_a"}),
			objRow("o_mech", "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_a"}),
			objRow("o_region", "VISIT", 1, 2, map[string]any{"region_id": "r1"}),
		},
		quest.DialoguesTable: {
			{"id": "dlg_0", "speaker_npc_id": "npc_lu", "text_key": "loc.dialogue.d0", "next_dialogue_id": "dlg_1",
				"choices": []any{}, "skippable": true, "voice_key": nil},
			{"id": "dlg_1", "speaker_npc_id": "npc_lu", "text_key": "loc.dialogue.d1", "next_dialogue_id": nil,
				"skippable": false, "voice_key": "loc.dialogue.d1.voice", "choices": []any{
					map[string]any{"option_id": "go", "text_key": "loc.dialogue.d1.go", "affects_outcome": true,
						"next_dialogue_id": "dlg_2"},
					map[string]any{"option_id": "ask", "text_key": "loc.dialogue.d1.ask", "affects_outcome": false,
						"next_dialogue_id": nil}}},
			{"id": "dlg_2", "speaker_npc_id": "npc_lu", "text_key": "loc.dialogue.d2", "next_dialogue_id": nil,
				"choices": []any{}, "skippable": true, "voice_key": nil},
			{"id": "dlg_other", "speaker_npc_id": "npc_lu", "text_key": "loc.dialogue.o", "next_dialogue_id": nil,
				"choices": []any{map[string]any{"option_id": "go", "text_key": "loc.dialogue.o.go",
					"affects_outcome": false, "next_dialogue_id": nil}}, "skippable": true, "voice_key": nil},
		},
		quest.BundlesTable: {{"id": "rb_main", "content_version": int64(2)}},
		limitsKey:          {limits()},
	}
}

func bindTest(t *testing.T, s source) quest.Rules {
	t.Helper()
	r, err := quest.BindRules(s)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestBindRulesFreezesVersionsAndSpecs(t *testing.T) {
	r := bindTest(t, testConfig())
	q, ok := r.Quest("q_kill")
	if !ok {
		t.Fatal("q_kill not bound")
	}
	if q.QuestVersion != "q_kill@1" || q.ObjectiveVersion != "o_kill@1,o_lm@1" || q.RewardVersion != "none" {
		t.Fatalf("versions %q %q %q", q.QuestVersion, q.ObjectiveVersion, q.RewardVersion)
	}
	if len(q.Objectives) != 2 || q.Objectives[0].Count != 3 || len(q.Objectives[0].Spec.MonsterIDs) != 2 ||
		q.Objectives[1].Spec.LandmarkID != "lm_a" {
		t.Fatalf("objectives %+v", q.Objectives)
	}
	if got := r.QuestIDs(); len(got) != 4 || got[0] != "q_kill" {
		t.Fatalf("quest ids %v", got)
	}
	if !r.HasChoice("dlg_1", "go") || r.HasChoice("dlg_1", "nope") || r.HasChoice("dlg_x", "go") {
		t.Fatal("dialogue choices")
	}
	m, _ := r.Quest("q_main")
	if m.RewardVersion != "rb_main@2" || m.AcceptNPC != "npc_lu" || m.SubmitNPC != "" || m.AcceptDialogue != "dlg_0" {
		t.Fatalf("q_main %+v", m)
	}
	if c := m.Objectives[0].Spec; c.DialogueID != "dlg_1" || len(c.DialogueIDs) != 2 || c.DialogueIDs[1] != "dlg_2" {
		t.Fatalf("choice spec %+v", c)
	}
}

func TestDialogueViewExpandsAtMostFourScreens(t *testing.T) {
	r := bindTest(t, testConfig())
	v := r.Dialogue("dlg_0")
	if v.GetDialogueId() != "dlg_0" || len(v.GetLines()) != 3 {
		t.Fatalf("view %v", v)
	}
	l1 := v.GetLines()[1]
	if l1.GetTextKey() != "loc.dialogue.d1" || l1.GetVoiceKey() != "loc.dialogue.d1.voice" || len(l1.GetOptions()) != 2 ||
		!l1.GetOptions()[0].GetAffectsOutcome() || l1.GetOptions()[0].GetNextDialogueId() != "dlg_2" {
		t.Fatalf("line %v", l1)
	}
	if v.GetLines()[0].GetNextDialogueId() != "dlg_1" || v.GetLines()[0].GetSpeakerNpcId() != "npc_lu" {
		t.Fatalf("first line %v", v.GetLines()[0])
	}
	s := testConfig()
	rows := s[quest.DialoguesTable][:0]
	for i := range 6 {
		next := any(nil)
		if i < 5 {
			next = fmt.Sprintf("c%d", i+1)
		}
		rows = append(rows, map[string]any{"id": fmt.Sprintf("c%d", i), "text_key": "loc.x", "next_dialogue_id": next,
			"choices": []any{}})
	}
	rows = append(rows, map[string]any{"id": "dlg_1", "text_key": "loc.x", "choices": []any{}},
		map[string]any{"id": "dlg_0", "text_key": "loc.x", "choices": []any{}})
	s[quest.DialoguesTable] = rows
	if got := bindTest(t, s).Dialogue("c0"); len(got.GetLines()) != 4 {
		t.Fatalf("chain of 6 gave %d screens, want 4", len(got.GetLines()))
	}
	if r.Dialogue("") != nil || r.Dialogue("nope") != nil {
		t.Fatal("empty dialogue has a view")
	}
}

func TestBindRulesRejectsUnimplementedObjectiveTypes(t *testing.T) {
	for _, typ := range []string{"ESCORT", "DEFEND", "CRAFT", "TRADE"} {
		s := testConfig()
		s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable], objRow("o_x", typ, 1, 1, nil))
		_, err := quest.BindRules(s)
		if err == nil || !strings.Contains(err.Error(), "本阶段未实现") {
			t.Errorf("%s: err %v, want 本阶段未实现", typ, err)
		}
	}
}

func TestBindRulesRejectsBrokenReferences(t *testing.T) {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable], questRow("q_bad", "SIDE", nil, "o_missing"))
	if _, err := quest.BindRules(s); err == nil {
		t.Error("unknown objective bound")
	}
	s = testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable], questRow("q_bad", "SIDE", []string{"q_nowhere"}, "o_kill"))
	if _, err := quest.BindRules(s); err == nil {
		t.Error("unknown prerequisite bound")
	}
}

// 自动校验（P2-B15）：任务前置图无环；每条任务有可达入口（接取 NPC 或接取来源）。
func TestBindRulesRejectsCyclesAndUnreachableQuests(t *testing.T) {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable], questRow("q_c1", "SIDE", []string{"q_c2"}, "o_kill"),
		questRow("q_c2", "SIDE", []string{"q_c1"}, "o_kill"))
	if _, err := quest.BindRules(s); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("prerequisite cycle: err %v", err)
	}
	s = testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable], questRow("q_self", "SIDE", []string{"q_self"}, "o_kill"))
	if _, err := quest.BindRules(s); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("self prerequisite: err %v", err)
	}
	s = testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable], with(questRow("q_lost", "SIDE", nil, "o_kill"),
		map[string]any{"accept_sources": anys()}))
	if _, err := quest.BindRules(s); err == nil || !strings.Contains(err.Error(), "entry") {
		t.Errorf("quest without an entry: err %v", err)
	}
}

func TestBindRulesReadsTheLimits(t *testing.T) {
	r := bindTest(t, testConfig())
	for typ, want := range map[string]int{"TUTORIAL": 1, "MAIN": 1, "SIDE": 5, "WEEKLY_REGION": 1, "BOUNTY": 3,
		"TRIAL": 1, "GUILD": 2, "RANGER": 2, "MANHUNT": 1} {
		if got, ok := r.AcceptCap(typ); !ok || got != want {
			t.Errorf("cap of %s = %d, %v; want %d", typ, got, ok, want)
		}
	}
	// World events do not take a place on the quest bar (14 §3): no cap.
	if got, ok := r.AcceptCap("WORLD_EVENT"); ok {
		t.Errorf("WORLD_EVENT has cap %d", got)
	}
	if r.HUDPinMax() != 8 || r.MapNavMax() != 3 {
		t.Errorf("hud %d nav %d, want 8 and 3", r.HUDPinMax(), r.MapNavMax())
	}
	// ISS-325①: tutorial, then main, ahead of the acceptance order.
	if got := r.PinPriority(); strings.Join(got, ",") != "TUTORIAL,MAIN" {
		t.Errorf("pin priority %v, want TUTORIAL,MAIN", got)
	}
}

func TestBindRulesRejectsBrokenLimits(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"no hud cap":   func(m map[string]any) { delete(m, "hud_pin_max") },
		"no nav cap":   func(m map[string]any) { delete(m, "map_nav_max") },
		"zero cap":     func(m map[string]any) { m["cap.side"] = int64(0) },
		"unknown type": func(m map[string]any) { m["cap.dragon"] = int64(1) },
		"zero hud":     func(m map[string]any) { m["hud_pin_max"] = int64(0) },
		"stray key":    func(m map[string]any) { m["other"] = int64(1) },
		"not a number": func(m map[string]any) { m["cap.side"] = "five" },
		"fractional":   func(m map[string]any) { m["cap.side"] = 1.5 },
		// ISS-325①: the automatic pin priority names quest types on the quest bar, each once.
		"no pin priority":       func(m map[string]any) { delete(m, "hud_pin_priority_type_ids") },
		"priority not a list":   func(m map[string]any) { m["hud_pin_priority_type_ids"] = int64(1) },
		"priority unknown type": func(m map[string]any) { m["hud_pin_priority_type_ids"] = anys("DRAGON") },
		"priority off the bar":  func(m map[string]any) { m["hud_pin_priority_type_ids"] = anys("WORLD_EVENT") },
		"priority twice":        func(m map[string]any) { m["hud_pin_priority_type_ids"] = anys("MAIN", "MAIN") },
		"priority not a string": func(m map[string]any) { m["hud_pin_priority_type_ids"] = []any{int64(1)} },
		"count given as a list": func(m map[string]any) { m["hud_pin_max"] = anys("8") },
	} {
		s := testConfig()
		l := limits()
		mutate(l)
		s[limitsKey] = []map[string]any{l}
		if _, err := quest.BindRules(s); err == nil {
			t.Errorf("%s: bound", name)
		}
	}
	s := testConfig()
	delete(s, limitsKey)
	if _, err := quest.BindRules(s); err == nil {
		t.Error("missing parameter set: bound")
	}
}
