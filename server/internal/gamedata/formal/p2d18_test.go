package formal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
)

// P2-D18 (ISS-343): Qingqiu side quests SQ102 and SQ107 with their ordered
// interaction groups (P2-A19) and SQ107's acceptance on entering 断尾石
// (P2-B20); 03_content/08 §1, §2;
// 03_content/11 §1, §2; 03_content/10 §3.1, §6; 02_requirements/25 §3.1.

type p2d18Quest struct {
	id, prereq         string
	acceptNPC, submit  string // "" for none
	trigger            string // accept_trigger_landmark_id
	objectives         []string
	prereqs            map[string][]string // objective → prerequisite objectives
	group, mechanic    string              // the ordered group and its mechanic event
	groupLen           int
	cultivation, stone int64
	material           int64 // pieces of the region's bound refining material (25 §3.1)
	entitlements       []string
	dialogueKeys       []string
	dialogueRows       []string // dlg_<id>_<suffix> rows spoken by acceptNPC
}

var p2d18Side = []p2d18Quest{
	// SQ102 祠灯不燃：阿绫；设计前置 SQ101（未录，临时取 SQ101 自己的前置 MQ102）；松脂 ×3 → 清理灯座 → 按月相点 4 盏灯；
	// QS-B；青石砂 1 份、壁画图鉴。
	{id: "sq102", prereq: "mq102", acceptNPC: "npc_qh_04", submit: "npc_qh_04",
		objectives: []string{"INTERACT", "INTERACT", "INTERACT", "INTERACT", "MECHANIC"},
		prereqs: map[string][]string{
			"obj_sq102_clean": {"obj_sq102_resin_1", "obj_sq102_resin_2", "obj_sq102_resin_3"},
			"obj_sq102_lamps": {"obj_sq102_clean"}},
		group: "grp_sq102_lamps", mechanic: "mech_sq102_lamps_lit", groupLen: 4,
		cultivation: 25, stone: 10, material: 1, entitlements: []string{"CODEX"},
		dialogueKeys: []string{"a01", "m01", "c01", "p01"}, dialogueRows: []string{"a01", "c01"}},
	// SQ107 月影照错门：断尾石自动触发、MQ103 后；水面月影 → 3 面铜镜（错序只重置镜面）→ 侧室旧路标；完成即交；
	// QS-B；绑定青石砂 1 份、旧路图鉴。
	{id: "sq107", prereq: "mq103", trigger: "lm_qh_duanwei",
		objectives: []string{"INTERACT", "MECHANIC", "INTERACT"},
		prereqs: map[string][]string{
			"obj_sq107_mirrors": {"obj_sq107_moon"},
			"obj_sq107_waymark": {"obj_sq107_mirrors"}},
		group: "grp_sq107_mirrors", mechanic: "mech_sq107_mirrors_aligned", groupLen: 3,
		cultivation: 25, stone: 10, material: 1, entitlements: []string{"CODEX"},
		dialogueKeys: []string{"a01", "m01", "c01", "p01"}},
}

// Prerequisite, acceptance (NPC or landmark trigger), kind SIDE, objective
// chain in order (P2-B21) and at least two objective types (14 §9).
func TestP2D18SideQuestsMatchDesign(t *testing.T) {
	quests, objectives, _, _ := p2d07Rows(t)
	for _, want := range p2d18Side {
		q, ok := quests[want.id]
		if !ok {
			t.Errorf("%s not configured", want.id)
			continue
		}
		if got := strs(q["prerequisites"]); !slices.Equal(got, []string{want.prereq}) {
			t.Errorf("%s prerequisites %v, want [%s]", want.id, got, want.prereq)
		}
		if str(q["type"]) != "SIDE" || str(q["status"]) != "active" || str(q["repeat"]) != "NONE" {
			t.Errorf("%s type %v status %v repeat %v", want.id, q["type"], q["status"], q["repeat"])
		}
		if str(q["accept_npc_id"]) != want.acceptNPC || str(q["submit_npc_id"]) != want.submit ||
			str(q["accept_trigger_landmark_id"]) != want.trigger {
			t.Errorf("%s accept %v submit %v trigger %v, want %q %q %q", want.id, q["accept_npc_id"],
				q["submit_npc_id"], q["accept_trigger_landmark_id"], want.acceptNPC, want.submit, want.trigger)
		}
		wantSources := []string{"NPC_DIALOGUE"}
		if want.trigger != "" {
			wantSources = []string{"LANDMARK_ENTER"}
		}
		if got := strs(q["accept_sources"]); !slices.Equal(got, wantSources) {
			t.Errorf("%s accept_sources %v, want %v", want.id, got, wantSources)
		}
		var types []string
		kinds := map[string]bool{}
		for _, oid := range strs(q["objective_ids"]) {
			o := objectives[oid]
			e := str(o["event_type"])
			types = append(types, e)
			kinds[e] = true
			if got := strs(o["prerequisite_objective_ids"]); !slices.Equal(got, want.prereqs[oid]) {
				t.Errorf("%s prerequisites %v, want %v", oid, got, want.prereqs[oid])
			}
			if e == "MECHANIC" && (str(o["mechanic_event_id"]) != want.mechanic || ival(t, o["count"]) != 1) {
				t.Errorf("%s mechanic %v count %v, want %s ×1", oid, o["mechanic_event_id"], o["count"], want.mechanic)
			}
		}
		if !slices.Equal(types, want.objectives) || len(kinds) < 2 {
			t.Errorf("%s objective types %v, want %v (at least two kinds)", want.id, types, want.objectives)
		}
	}
	qr, err := quest.BindRules(snap(t))
	if err != nil {
		t.Fatalf("quest domain does not bind: %v", err)
	}
	for _, want := range p2d18Side {
		if q, ok := qr.Quest(want.id); !ok || q.Type != "SIDE" {
			t.Errorf("quest domain %s: %+v %v", want.id, q, ok)
		}
	}
}

// SQ104 needs 狐火林 discovered (08 §2 “发现狐火林”; ISS-364 ends the
// temporary ISS-343 rule): an ordinary landmark of w01 at the design spot
// (03_content/10 §3.1), its marker enabled, discovered within 8 m
// (03_content/10 §6 地标发现半径).
func TestP2D18SQ104NeedsFoxfireWood(t *testing.T) {
	quests, _, _, _ := p2d07Rows(t)
	q := quests["sq104"]
	if got := strs(q["prerequisite_landmark_ids"]); !slices.Equal(got, []string{"lm_qh_huohuolin"}) ||
		len(strs(q["prerequisites"])) != 0 || str(q["accept_npc_id"]) != "npc_wl_02" {
		t.Errorf("sq104 landmark prerequisites %v quest prerequisites %v accept %v", got, q["prerequisites"],
			q["accept_npc_id"])
	}
	lm, ok := byKey(t, table(t, "world/landmarks"), "id")["lm_qh_huohuolin"]
	if !ok || str(lm["map_id"]) != "w01" || str(lm["marker_id"]) != "lm_qh_huohuolin" || lm["is_waystone"] != false ||
		ival(t, lm["discover_radius_m"]) != 8 || str(lm["status"]) != "active" {
		t.Fatalf("landmark lm_qh_huohuolin %v (%v)", lm, ok)
	}
	if typ, on := p2d18Marker(t, "lm_qh_huohuolin"); typ != "LANDMARK" || !on {
		t.Errorf("w01 marker lm_qh_huohuolin %q enabled %v", typ, on)
	}
	rep := p2d07Report(t)
	if l := p2d07Line(rep, "CFG-X-QUEST-TRIGGER"); l.Failed() {
		t.Errorf("CFG-X-QUEST-TRIGGER findings %v", l.Findings)
	}
}

// The ordered groups: on w01, enabled INTERACT markers, each marker in
// one group only and in no INTERACT objective, the group's event counted
// by its quest's MECHANIC objective; a wrong order resets (SQ107: 错序只
// 重置镜面; SQ102 the same rule, 03_content/10 §6 环境谜题). The world
// runtime parses them and CFG-X-INTERACT-GROUP, CFG-X-MAP-REFS pass.
func TestP2D18InteractGroups(t *testing.T) {
	_, objectives, _, _ := p2d07Rows(t)
	groups := byKey(t, table(t, igroup.Table), "id")
	interactRefs := map[string]bool{}
	for _, o := range objectives {
		if str(o["event_type"]) == "INTERACT" {
			interactRefs[str(o["interact_marker_id"])] = true
		}
	}
	owner := map[string]string{}
	for _, want := range p2d18Side {
		g, ok := groups[want.group]
		if !ok {
			t.Errorf("group %s not configured", want.group)
			continue
		}
		if str(g["map_id"]) != "w01" || str(g["mechanic_event_id"]) != want.mechanic ||
			str(g["wrong_order"]) != "RESET" || str(g["status"]) != "active" {
			t.Errorf("group %s %v", want.group, g)
		}
		markers := strs(g["marker_ids"])
		if len(markers) != want.groupLen {
			t.Errorf("group %s markers %v, want %d", want.group, markers, want.groupLen)
		}
		for _, m := range markers {
			if typ, on := p2d18Marker(t, m); typ != "INTERACT" || !on {
				t.Errorf("group %s marker %s: %q enabled %v", want.group, m, typ, on)
			}
			if prev, dup := owner[m]; dup {
				t.Errorf("marker %s in %s and %s", m, prev, want.group)
			}
			owner[m] = want.group
			if interactRefs[m] {
				t.Errorf("group marker %s is also an INTERACT objective's point", m)
			}
		}
	}
	for id, g := range groups {
		for _, m := range strs(g["marker_ids"]) {
			if o, ok := owner[m]; ok && o != id {
				t.Errorf("marker %s of %s also in %s", m, owner[m], id)
			}
		}
	}
	if _, err := igroup.SetFrom(snap(t).ActiveRows(igroup.Table)); err != nil {
		t.Errorf("world runtime does not parse the groups: %v", err)
	}
	rep := p2d07Report(t)
	for _, id := range []string{"CFG-X-INTERACT-GROUP", "CFG-X-QUEST-TRIGGER", "CFG-X-OBJ-PREREQ",
		"CFG-CHK-001", "CFG-CHK-008", "CFG-X-QUEST-NPC-SERVICE"} {
		l := p2d07Line(rep, id)
		if l.Status != check.StatusActive || l.Failed() {
			t.Errorf("%s: status %s findings %v", id, l.Status, l.Findings)
		}
	}
}

// Every INTERACT objective names a w01 INTERACT marker; the NPC is
// configured.
func TestP2D18References(t *testing.T) {
	quests, objectives, _, _ := p2d07Rows(t)
	npcs := byKey(t, table(t, "npc/npcs"), "id")
	for _, want := range p2d18Side {
		if want.acceptNPC != "" {
			if _, ok := npcs[want.acceptNPC]; !ok {
				t.Errorf("%s NPC %s not configured", want.id, want.acceptNPC)
			}
		}
		for _, oid := range strs(quests[want.id]["objective_ids"]) {
			o := objectives[oid]
			if str(o["event_type"]) != "INTERACT" {
				continue
			}
			if typ, on := p2d18Marker(t, str(o["interact_marker_id"])); str(o["map_id"]) != "w01" || typ != "INTERACT" || !on {
				t.Errorf("%s interaction point %v on %v: %q enabled %v", oid, o["interact_marker_id"], o["map_id"], typ, on)
			}
		}
	}
}

// Both bundles take QS-B (25 §3.1 by rules/econ: 25/10) plus one piece of
// the region's bound refining material (08 names 青石砂), book to
// QUEST-SIDE, are at least half bound by value and the reward ledger
// accepts them; the codex entries await their system.
func TestP2D18BundlesAtQSB(t *testing.T) {
	quests, _, bundles, _ := p2d07Rows(t)
	ep := p2d07Econ(t)
	r, err := econ.StandardR(ep, "lianqi")
	if err != nil {
		t.Fatal(err)
	}
	refine := byKey(t, table(t, "prod/refine_material"), "realm")
	mat := str(refine["lianqi"]["material_id"])
	realm := build.RealmID("lianqi")
	var stay int64
	for _, rr := range ep.Realms {
		if rr.Realm == realm {
			stay = rr.StayMilliHours
		}
	}
	for _, want := range p2d18Side {
		id := str(quests[want.id]["reward_bundle_id"])
		b, ok := bundles[id]
		if !ok {
			t.Errorf("%s bundle %q not configured", want.id, id)
			continue
		}
		got, err := econ.QuestPackageReward(ep, build.Node(ival(t, b["node"])), econ.QuestPackageID("QS-B"))
		if err != nil {
			t.Fatal(err)
		}
		if str(b["package_id"]) != "QS-B" || got.Cultivation != want.cultivation || got.SpiritStone != want.stone ||
			ival(t, b["cultivation_new"]) != want.cultivation || ival(t, b["spirit_stone_new"]) != want.stone ||
			ival(t, b["material_new"]) != 0 || len(list(b["equipment_grants"])) != 0 {
			t.Errorf("%s package %v amounts %v/%v/%v (rules/econ %+v)", id, b["package_id"], b["cultivation_new"],
				b["spirit_stone_new"], b["material_new"], got)
		}
		items := list(b["item_grants"])
		if len(items) != 1 || str(obj(items[0])["item_id"]) != mat || ival(t, obj(items[0])["amount"]) != want.material ||
			str(obj(items[0])["binding"]) != "CHARACTER" {
			t.Errorf("%s item_grants %v, want %d × %s bound", id, items, want.material, mat)
		}
		if str(b["budget_id"]) != "BUD-QUEST/CULT-QUEST" || str(b["quest_sub_budget_id"]) != "QUEST-SIDE" ||
			str(b["period"]) != "CHARACTER_LIFETIME" || str(b["source_class"]) != "QUEST" ||
			str(b["bound_policy"]) != "BOUND" || str(b["source_id"]) != want.id+".qs_b" ||
			ival(t, b["expected_claim_rate"]) != 7000 || ival(t, b["expected_eligible_accounts"]) <= 0 {
			t.Errorf("%s contract %v", id, b)
		}
		vec := obj(b["budget_vector"])
		if ival(t, vec["cultivation"]) != want.cultivation*1000 || ival(t, vec["spirit_stone"]) != want.stone*1000 ||
			ival(t, vec["material"]) != want.material*1000 || ival(t, vec["equipment"]) != 0 {
			t.Errorf("%s budget_vector %v", id, vec)
		}
		bound := want.cultivation*1000*1_000_000/r.Cultivation + want.material*1000*1_000_000/r.Material
		if unbound := want.stone * 1000 * 1_000_000 / r.SpiritStone; bound < unbound {
			t.Errorf("%s bound value %d < unbound %d (millionths of R_i)", id, bound, unbound)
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
			Vector: econ.RewardVector{Cultivation: ival(t, vec["cultivation"]), SpiritStone: ival(t, vec["spirit_stone"]),
				Material: ival(t, vec["material"]), Equipment: ival(t, vec["equipment"])},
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

// Dialogue keys A01, M01, C01, P01 on each quest (11 §1); SQ102's accept
// and completion screens are 阿绫's; SQ107 has no NPC screen (系统 and 玩家
// lines are objective hints, 阿绫's P01 only a key); every hint is a key
// of its quest.
func TestP2D18DialogueKeys(t *testing.T) {
	quests, objectives, _, dialogues := p2d07Rows(t)
	for _, want := range p2d18Side {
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
			if !ok || str(d["speaker_npc_id"]) != want.acceptNPC || str(d["text_key"]) != "loc.dialogue."+want.id+"."+s {
				t.Errorf("dialogue dlg_%s_%s %v (%v)", want.id, s, d, ok)
			}
		}
		if want.acceptNPC != "" && (str(q["accept_dialogue_id"]) != "dlg_"+want.id+"_a01" ||
			str(q["submit_dialogue_id"]) != "dlg_"+want.id+"_c01") {
			t.Errorf("%s accept/submit dialogue %v %v", want.id, q["accept_dialogue_id"], q["submit_dialogue_id"])
		}
		hinted := 0
		for _, oid := range strs(q["objective_ids"]) {
			if h := str(objectives[oid]["hint_key"]); h != "" {
				hinted++
				if !slices.Contains(keys, h) {
					t.Errorf("%s hint %s is not a key of %s", oid, h, want.id)
				}
			}
		}
		if hinted == 0 {
			t.Errorf("%s: M01 is no objective's hint", want.id)
		}
	}
	for id := range dialogues {
		if strings.HasPrefix(id, "dlg_sq107_") {
			t.Errorf("dialogue %s: SQ107 has no NPC screen", id)
		}
	}
}

// p2d18Marker is the type and enabled flag of a w01 marker.
func p2d18Marker(t *testing.T, id string) (string, bool) {
	t.Helper()
	typ, ok := p2d07MapPoints(t, "w01")[id]
	if !ok {
		return "", false
	}
	return typ, p2d18Enabled(t, id)
}

// p2d18Enabled reads the enabled flag of w01 marker id (a missing flag is
// enabled, data/maps/README.md).
func p2d18Enabled(t *testing.T, id string) bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoData, "maps", "w01", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if got, ok := p2d07Field(line, "id"); ok && got == id {
			v, set := p2d07Field(line, "enabled")
			return !set || v == "true"
		}
	}
	return false
}
