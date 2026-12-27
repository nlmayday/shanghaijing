package formal

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/observe"
	"github.com/nlmayday/shanghaijing/server/internal/world/personal"
)

// P2-D19 (ISS-343, ISS-365, ISS-367, ISS-368): Qingqiu side quests SQ105
// (a personal echo watched for 15 s, P2-A20/A21) and SQ106 (faction view
// V01–V04, P2-B19; the weakened yaowei as a personal unit, P2-A20);
// 03_content/08 §2; 03_content/11 §2, §7.2; 03_content/10 §3.1, §6;
// 02_requirements/25 §3.1.

type p2d19Quest struct {
	id, prereq, npc string
	objectives      []string            // event types in order
	prereqs         map[string][]string // objective → prerequisite objectives
	entitlements    []string
	dialogueKeys    []string
	dialogueRows    []string // dlg_<id>_<suffix> spoken by npc
}

var p2d19Side = []p2d19Quest{
	// SQ105 断尾并非祭品：白砚，MQ104 后；检查断尾石刻痕 → 观察残像坚持 15 秒 → 带回魂印（交付）；QS-A；
	// 兽魂碎片 ×1 绑定（兽魂受限来源，不计 R_i）、图鉴修订。
	{id: "sq105", prereq: "mq104", npc: "npc_qh_02",
		objectives:   []string{"INTERACT", "MECHANIC"},
		prereqs:      map[string][]string{"obj_sq105_watch": {"obj_sq105_scar"}},
		entitlements: []string{"SOUL_FRAGMENT", "CODEX"},
		dialogueKeys: []string{"a01", "m01", "c01", "p01"}, dialogueRows: []string{"a01", "c01"}},
	// SQ106 一剑之前：闻溪照，MQ105 后；查看 3 处破坏 → 与顾长林、阿绫分别对话 → 听取本门派解释 →
	// 侧移避开一次扇形重击、击败弱化妖卫；QS-A；门派纪念剑穗外观。
	{id: "sq106", prereq: "mq105", npc: "npc_qm_02",
		objectives: []string{"INTERACT", "INTERACT", "INTERACT", "CHOICE", "CHOICE", "CHOICE", "MECHANIC", "KILL"},
		prereqs: map[string][]string{
			"obj_sq106_gu":    {"obj_sq106_damage_1", "obj_sq106_damage_2", "obj_sq106_damage_3"},
			"obj_sq106_ling":  {"obj_sq106_damage_1", "obj_sq106_damage_2", "obj_sq106_damage_3"},
			"obj_sq106_view":  {"obj_sq106_gu", "obj_sq106_ling"},
			"obj_sq106_dodge": {"obj_sq106_view"},
			"obj_sq106_kill":  {"obj_sq106_view"}},
		entitlements: []string{"COSMETIC"},
		dialogueKeys: []string{"a01", "m01", "c01", "p01", "t01", "t02", "v01", "v02", "v03", "v04"},
		dialogueRows: []string{"a01", "c01"}},
}

func TestP2D19SideQuestsMatchDesign(t *testing.T) {
	quests, objectives, _, _ := p2d07Rows(t)
	for _, want := range p2d19Side {
		q, ok := quests[want.id]
		if !ok {
			t.Errorf("%s not configured", want.id)
			continue
		}
		if got := strs(q["prerequisites"]); !slices.Equal(got, []string{want.prereq}) {
			t.Errorf("%s prerequisites %v, want [%s]", want.id, got, want.prereq)
		}
		if str(q["type"]) != "SIDE" || str(q["status"]) != "active" || str(q["repeat"]) != "NONE" ||
			str(q["accept_npc_id"]) != want.npc || str(q["submit_npc_id"]) != want.npc ||
			!slices.Equal(strs(q["accept_sources"]), []string{"NPC_DIALOGUE"}) {
			t.Errorf("%s type %v status %v repeat %v accept %v submit %v sources %v", want.id, q["type"], q["status"],
				q["repeat"], q["accept_npc_id"], q["submit_npc_id"], q["accept_sources"])
		}
		var types []string
		for _, oid := range strs(q["objective_ids"]) {
			o := objectives[oid]
			types = append(types, str(o["event_type"]))
			if got := strs(o["prerequisite_objective_ids"]); !slices.Equal(got, want.prereqs[oid]) {
				t.Errorf("%s prerequisites %v, want %v", oid, got, want.prereqs[oid])
			}
		}
		if !slices.Equal(types, want.objectives) {
			t.Errorf("%s objective types %v, want %v", want.id, types, want.objectives)
		}
	}
	o := objectives["obj_sq105_watch"]
	if str(o["mechanic_event_id"]) != "mech_sq105_echo_watched" || ival(t, o["count"]) != 1 {
		t.Errorf("obj_sq105_watch %v", o)
	}
	if o := objectives["obj_sq106_dodge"]; str(o["mechanic_event_id"]) != "mech_heavy_hit_dodged" || ival(t, o["count"]) != 1 {
		t.Errorf("obj_sq106_dodge %v", o)
	}
	if o := objectives["obj_sq106_kill"]; !slices.Equal(strs(o["monster_ids"]), []string{"m104_sq106"}) ||
		ival(t, o["count"]) != 1 {
		t.Errorf("obj_sq106_kill %v", o)
	}
	qr, err := quest.BindRules(snap(t))
	if err != nil {
		t.Fatalf("quest domain does not bind: %v", err)
	}
	for _, want := range p2d19Side {
		if q, ok := qr.Quest(want.id); !ok || q.Type != "SIDE" {
			t.Errorf("quest domain %s: %+v %v", want.id, q, ok)
		}
	}
}

// The two personal units (P2-A20): SQ105's echo serves the observation's
// MECHANIC event, SQ106's weakened yaowei its own KILL; each template is a
// quest_personal variant in no spawn pool, the echo a variant of M106
// (狐灵异种), the yaowei of M104 weakened by its own node only (one below
// EL-QH-1's spawn node); the trigger markers are enabled EVENT markers of
// w01. The observation (P2-A21) lists the echo and the wild M106 (08 §2
// “遇到野外M106时同样可完成”), 15 s.
func TestP2D19PersonalUnitsAndObservation(t *testing.T) {
	units := byKey(t, table(t, personal.Table), "unit_id")
	tpls := byKey(t, table(t, "monster/monster_templates"), "id")
	want := map[string]struct{ monster, marker, kind, ref, base string }{
		"pu_sq105_echo":  {"m106_sq105", "ev_qh_sq105_echo", "MECHANIC", "mech_sq105_echo_watched", "m106"},
		"pu_sq106_guard": {"m104_sq106", "ev_qh_sq106_guard", "KILL", "m104_sq106", "m104"},
	}
	if len(units) != len(want) {
		t.Errorf("%d personal units, want %d", len(units), len(want))
	}
	for id, w := range want {
		u, ok := units[id]
		if !ok {
			t.Errorf("personal unit %s not configured", id)
			continue
		}
		if str(u["map_id"]) != "w01" || str(u["monster_id"]) != w.monster || str(u["trigger_marker_id"]) != w.marker ||
			str(u["objective_event_type"]) != w.kind || str(u["objective_ref"]) != w.ref || str(u["status"]) != "active" {
			t.Errorf("personal unit %s %v", id, u)
		}
		if typ, on := p2d18Marker(t, w.marker); typ != "EVENT" || !on {
			t.Errorf("%s trigger %s: %q enabled %v", id, w.marker, typ, on)
		}
		tpl, base := tpls[w.monster], tpls[w.base]
		if tpl == nil || !slices.Contains(strs(tpl["tags"]), personal.Tag) || str(tpl["status"]) != "active" {
			t.Errorf("template %s %v", w.monster, tpl)
			continue
		}
		if str(tpl["rank"]) != str(base["rank"]) || tpl["hp_fp_override"] != nil {
			t.Errorf("%s rank %v hp override %v, want %s's rank and no override", w.monster, tpl["rank"],
				tpl["hp_fp_override"], w.base)
		}
	}
	if tpl := tpls["m104_sq106"]; tpl != nil && (ival(t, tpl["node_lo"]) != 1 || ival(t, tpl["node_hi"]) != 1) {
		t.Errorf("m104_sq106 nodes %v–%v, want 1 (EL-QH-1 spawns m104 at node 2)", tpl["node_lo"], tpl["node_hi"])
	}
	for _, g := range table(t, "world/spawn_groups") {
		for _, m := range strs(g["monster_pool"]) {
			if m == "m106_sq105" || m == "m104_sq106" {
				t.Errorf("spawn group %v draws personal template %s", g["id"], m)
			}
		}
	}
	obs := byKey(t, table(t, observe.Table), "observation_id")
	o, ok := obs["obs_sq105_echo"]
	if !ok || str(o["mechanic_event_id"]) != "mech_sq105_echo_watched" ||
		!slices.Equal(strs(o["monster_ids"]), []string{"m106_sq105", "m106"}) || ival(t, o["duration_ms"]) != 15_000 {
		t.Errorf("observation obs_sq105_echo %v (%v)", o, ok)
	}
	if _, err := personal.SetFrom(snap(t).ActiveRows(personal.Table)); err != nil {
		t.Errorf("world runtime does not parse the personal units: %v", err)
	}
	if _, err := observe.SetFrom(snap(t).ActiveRows(observe.Table)); err != nil {
		t.Errorf("world runtime does not parse the observations: %v", err)
	}
	rep := p2d07Report(t)
	for _, id := range []string{check.ExtraPersonalUnit, check.ExtraObservation, check.ExtraFactionView,
		"CFG-X-OBJ-PREREQ", "CFG-CHK-001", "CFG-CHK-005", "CFG-CHK-008", "CFG-X-QUEST-NPC-SERVICE",
		"CFG-X-MONSTER-ASSET"} {
		l := p2d07Line(rep, id)
		if l.Status != check.StatusActive || l.Failed() {
			t.Errorf("%s: status %s findings %v", id, l.Status, l.Findings)
		}
	}
}

// SQ106's faction view (11 §7.2): V01 青冥 闻溪照, V02 镇岳 石见微, V03 百草 苏蘅,
// V04 万灵 鹿青崖; one confirm option (loc.dialogue.ch1.nod, ISS-368); hung
// on 阿绫 after both talks (ISS-368 ruling: the one the player is visiting
// anyway, no remote message); the listen objective names its option.
func TestP2D19FactionView(t *testing.T) {
	_, objectives, _, dialogues := p2d07Rows(t)
	d, ok := dialogues["dlg_sq106_v"]
	if !ok {
		t.Fatal("dlg_sq106_v not configured")
	}
	if str(d["speaker_npc_id"]) != "npc_qh_04" || str(d["text_key"]) != "loc.dialogue.sq106.v01" {
		t.Errorf("dlg_sq106_v speaker %v text %v", d["speaker_npc_id"], d["text_key"])
	}
	wantViews := [][3]string{{"qmj", "npc_qm_02", "loc.dialogue.sq106.v01"}, {"zyw", "npc_zy_02", "loc.dialogue.sq106.v02"},
		{"bcd", "npc_bs_01", "loc.dialogue.sq106.v03"}, {"wly", "npc_wl_02", "loc.dialogue.sq106.v04"}}
	views := list(d["faction_views"])
	if len(views) != len(wantViews) {
		t.Fatalf("faction_views %v", views)
	}
	for i, v := range views {
		m := obj(v)
		if got := [3]string{str(m["class_id"]), str(m["speaker_npc_id"]), str(m["text_key"])}; got != wantViews[i] {
			t.Errorf("faction view %d %v, want %v", i, got, wantViews[i])
		}
	}
	ch := list(d["choices"])
	if len(ch) != 1 || str(obj(ch[0])["option_id"]) != "sq106_heard" || str(obj(ch[0])["text_key"]) != "loc.dialogue.ch1.nod" ||
		obj(ch[0])["affects_outcome"] != false {
		t.Errorf("dlg_sq106_v choices %v", ch)
	}
	o := objectives["obj_sq106_view"]
	if str(o["dialogue_id"]) != "dlg_sq106_v" || len(list(o["options"])) != 1 ||
		str(obj(list(o["options"])[0])["option_id"]) != "sq106_heard" {
		t.Errorf("obj_sq106_view %v", o)
	}
	for oid, npc := range map[string]string{"obj_sq106_gu": "npc_qh_03", "obj_sq106_ling": "npc_qh_04"} {
		o := objectives[oid]
		if dd := dialogues[str(o["dialogue_id"])]; str(dd["speaker_npc_id"]) != npc {
			t.Errorf("%s dialogue %v speaker %v, want %s", oid, o["dialogue_id"], dd["speaker_npc_id"], npc)
		}
	}
}

// Both bundles take QS-A (25 §3.1 by rules/econ: 30/12), no material, book
// to QUEST-SIDE, are at least half bound and pass the ledger; the soul
// fragment, codex revision and the tassel cosmetic await their systems.
func TestP2D19BundlesAtQSA(t *testing.T) {
	quests, _, bundles, _ := p2d07Rows(t)
	ep := p2d07Econ(t)
	r, err := econ.StandardR(ep, "lianqi")
	if err != nil {
		t.Fatal(err)
	}
	realm := build.RealmID("lianqi")
	var stay int64
	for _, rr := range ep.Realms {
		if rr.Realm == realm {
			stay = rr.StayMilliHours
		}
	}
	for _, want := range p2d19Side {
		id := str(quests[want.id]["reward_bundle_id"])
		b, ok := bundles[id]
		if !ok {
			t.Errorf("%s bundle %q not configured", want.id, id)
			continue
		}
		got, err := econ.QuestPackageReward(ep, build.Node(ival(t, b["node"])), econ.QuestPackageID("QS-A"))
		if err != nil {
			t.Fatal(err)
		}
		if str(b["package_id"]) != "QS-A" || got.Cultivation != 30 || got.SpiritStone != 12 ||
			ival(t, b["cultivation_new"]) != 30 || ival(t, b["spirit_stone_new"]) != 12 || ival(t, b["material_new"]) != 0 ||
			len(list(b["item_grants"])) != 0 || len(list(b["equipment_grants"])) != 0 {
			t.Errorf("%s package %v amounts %v/%v/%v (rules/econ %+v)", id, b["package_id"], b["cultivation_new"],
				b["spirit_stone_new"], b["material_new"], got)
		}
		if str(b["budget_id"]) != "BUD-QUEST/CULT-QUEST" || str(b["quest_sub_budget_id"]) != "QUEST-SIDE" ||
			str(b["period"]) != "CHARACTER_LIFETIME" || str(b["source_class"]) != "QUEST" ||
			str(b["bound_policy"]) != "BOUND" || str(b["source_id"]) != want.id+".qs_a" ||
			ival(t, b["expected_claim_rate"]) != 7000 || ival(t, b["expected_eligible_accounts"]) <= 0 {
			t.Errorf("%s contract %v", id, b)
		}
		vec := obj(b["budget_vector"])
		if ival(t, vec["cultivation"]) != 30_000 || ival(t, vec["spirit_stone"]) != 12_000 ||
			ival(t, vec["material"]) != 0 || ival(t, vec["equipment"]) != 0 {
			t.Errorf("%s budget_vector %v", id, vec)
		}
		if bound, unbound := int64(30_000)*1_000_000/r.Cultivation, int64(12_000)*1_000_000/r.SpiritStone; bound < unbound {
			t.Errorf("%s bound value %d < unbound %d", id, bound, unbound)
		}
		var kinds []string
		for _, e := range list(b["entitlements"]) {
			kinds = append(kinds, str(obj(e)["entitlement_kind"]))
		}
		if !slices.Equal(kinds, want.entitlements) {
			t.Errorf("%s entitlements %v, want %v", id, kinds, want.entitlements)
		}
		accounts := ival(t, b["expected_eligible_accounts"])
		res, err := econ.CheckBundle(ep, econ.Bundle{ID: id, BudgetID: econ.BudgetID(str(b["budget_id"])),
			QuestSub: econ.SubBudgetID(str(b["quest_sub_budget_id"])), Realm: realm,
			Vector:                   econ.RewardVector{Cultivation: 30_000, SpiritStone: 12_000},
			ExpectedEligibleAccounts: accounts, ExpectedClaimRate: num.BPS(ival(t, b["expected_claim_rate"]))},
			econ.NewLedgerState(map[build.RealmID]int64{realm: accounts * stay}))
		if err != nil || !res.Accepted {
			t.Errorf("%s reward ledger: %v %+v", id, err, res.Violations)
		}
	}
	if _, err := reward.BindRules(snap(t), ep, p2d07Item(t)); err != nil {
		t.Errorf("reward domain does not bind: %v", err)
	}
}

// Dialogue keys (11 §1, §7.2), accept and completion screens of the quest
// giver, M01 as a hint; every INTERACT objective names an enabled w01
// INTERACT marker; 顾长林 has a QUEST service now (his SQ106 talk).
func TestP2D19DialogueAndReferences(t *testing.T) {
	quests, objectives, _, dialogues := p2d07Rows(t)
	for _, want := range p2d19Side {
		var keys []string
		for _, s := range want.dialogueKeys {
			keys = append(keys, "loc.dialogue."+want.id+"."+s)
		}
		q := quests[want.id]
		if got := strs(q["dialogue_keys"]); !slices.Equal(got, keys) {
			t.Errorf("%s dialogue_keys %v, want %v", want.id, got, keys)
		}
		for _, s := range want.dialogueRows {
			d, ok := dialogues["dlg_"+want.id+"_"+s]
			if !ok || str(d["speaker_npc_id"]) != want.npc || str(d["text_key"]) != "loc.dialogue."+want.id+"."+s {
				t.Errorf("dialogue dlg_%s_%s %v (%v)", want.id, s, d, ok)
			}
		}
		if str(q["accept_dialogue_id"]) != "dlg_"+want.id+"_a01" || str(q["submit_dialogue_id"]) != "dlg_"+want.id+"_c01" {
			t.Errorf("%s accept/submit dialogue %v %v", want.id, q["accept_dialogue_id"], q["submit_dialogue_id"])
		}
		hinted := false
		for _, oid := range strs(q["objective_ids"]) {
			o := objectives[oid]
			hinted = hinted || str(o["hint_key"]) == "loc.dialogue."+want.id+".m01"
			if str(o["event_type"]) != "INTERACT" {
				continue
			}
			if typ, on := p2d18Marker(t, str(o["interact_marker_id"])); str(o["map_id"]) != "w01" || typ != "INTERACT" || !on {
				t.Errorf("%s point %v: %q enabled %v", oid, o["interact_marker_id"], typ, on)
			}
		}
		if !hinted {
			t.Errorf("%s: M01 is no objective's hint", want.id)
		}
	}
	npc := byKey(t, table(t, "npc/npcs"), "id")["npc_qh_03"]
	svcs := byKey(t, table(t, "npc/shops"), "service_id")
	quested := false
	for _, s := range strs(npc["service_ids"]) {
		quested = quested || str(svcs[s]["type"]) == "QUEST"
	}
	if !quested {
		t.Errorf("npc_qh_03 services %v: no QUEST service for the SQ106 talk", npc["service_ids"])
	}
}
