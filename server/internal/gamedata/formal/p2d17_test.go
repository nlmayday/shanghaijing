package formal

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P2-D17 (ISS-343): Qingqiu side quests SQ103 and SQ104 entered with the
// objective sources the server has (03_content/08 §1, §2; 03_content/11
// §1, §2, §7.1; 02_requirements/25 §1.2, §3.1; 14 §5, §9).

type p2d17Quest struct {
	id, prereq, npc string
	objectives      []string // event_type of each objective, configuration order
	pkg             string
	cultivation     int64 // 25 §3.1 青丘（炼气）row
	stone           int64
	entitlements    []string // kind of each awaiting entitlement
	dialogueKeys    []string // key suffixes (03_content/11 §1)
}

var p2d17Side = []p2d17Quest{
	// SQ103 驿卒的第二封信：程鹤；MQ103 后；信纸 ×3、月祠界碑、回执（O01/O02）；QS-C；称号进度“守信之人”。
	{id: "sq103", prereq: "mq103", npc: "npc_qh_05",
		objectives: []string{"INTERACT", "INTERACT", "INTERACT", "INTERACT", "CHOICE"}, pkg: "QS-C",
		cultivation: 20, stone: 8, entitlements: []string{"TITLE"},
		dialogueKeys: []string{"a01", "m01", "c01", "p01", "o01", "o02", "r01", "r02"}},
	// SQ104 狐火迁路：鹿青崖；“发现狐火林”地标前置待 P2-B20（临时无前置）；狐火 ×3、M102 ×4、兽道；QS-A；万灵声望、狐火图鉴。
	{id: "sq104", npc: "npc_wl_02",
		objectives: []string{"INTERACT", "INTERACT", "INTERACT", "KILL", "INTERACT"}, pkg: "QS-A",
		cultivation: 30, stone: 12, entitlements: []string{"REPUTATION", "CODEX"},
		dialogueKeys: []string{"a01", "m01", "c01", "p01"}},
}

// Prerequisite, kind SIDE, NPCs, objective chain and at least two
// objective types (14 §9) as in the design tables; the quest domain binds.
func TestP2D17SideQuestsMatchDesign(t *testing.T) {
	quests, objectives, _, _ := p2d07Rows(t)
	for _, want := range p2d17Side {
		q, ok := quests[want.id]
		if !ok {
			t.Errorf("%s not configured", want.id)
			continue
		}
		var pre []string
		if want.prereq != "" {
			pre = []string{want.prereq}
		}
		if got := strs(q["prerequisites"]); !slices.Equal(got, pre) {
			t.Errorf("%s prerequisites %v, want %v", want.id, got, pre)
		}
		if str(q["type"]) != "SIDE" || str(q["status"]) != "active" || str(q["repeat"]) != "NONE" {
			t.Errorf("%s type %v status %v repeat %v", want.id, q["type"], q["status"], q["repeat"])
		}
		if str(q["accept_npc_id"]) != want.npc || str(q["submit_npc_id"]) != want.npc {
			t.Errorf("%s accept %v submit %v, want %s", want.id, q["accept_npc_id"], q["submit_npc_id"], want.npc)
		}
		var types []string
		kinds := map[string]bool{}
		for _, oid := range strs(q["objective_ids"]) {
			e := str(objectives[oid]["event_type"])
			types = append(types, e)
			kinds[e] = true
		}
		if !slices.Equal(types, want.objectives) || len(kinds) < 2 {
			t.Errorf("%s objective types %v, want %v (at least two kinds)", want.id, types, want.objectives)
		}
	}
	qr, err := quest.BindRules(snap(t))
	if err != nil {
		t.Fatalf("quest domain does not bind: %v", err)
	}
	for _, want := range p2d17Side {
		if q, ok := qr.Quest(want.id); !ok || q.Type != "SIDE" {
			t.Errorf("quest domain %s: %+v %v", want.id, q, ok)
		}
	}
}

// SQ104 kills four M102 (08 §2), counted only with reward eligibility; the
// SQ103 receipt choice is answered at 程鹤 with O01/O02, each leading to its
// response screen R01/R02 (11 §7.1), and changes nothing but the reply.
func TestP2D17ObjectiveDetails(t *testing.T) {
	_, objectives, _, dialogues := p2d07Rows(t)
	k := objectives["obj_sq104_kill"]
	if ival(t, k["count"]) != 4 || !slices.Equal(strs(k["monster_ids"]), []string{"m102"}) ||
		k["requires_reward_eligibility"] != true {
		t.Errorf("obj_sq104_kill %v", k)
	}
	c := objectives["obj_sq103_receipt"]
	d, ok := dialogues[str(c["dialogue_id"])]
	if !ok || str(d["speaker_npc_id"]) != "npc_qh_05" {
		t.Fatalf("obj_sq103_receipt dialogue %v (%v)", c["dialogue_id"], d)
	}
	want := map[string][2]string{"sq103_read": {"loc.dialogue.sq103.o01", "dlg_sq103_r01"},
		"sq103_sealed": {"loc.dialogue.sq103.o02", "dlg_sq103_r02"}}
	var objOpts []string
	for _, o := range list(c["options"]) {
		m := obj(o)
		objOpts = append(objOpts, str(m["option_id"]))
		if m["affects_outcome"] != false || str(m["text_key"]) != want[str(m["option_id"])][0] {
			t.Errorf("objective option %v", m)
		}
	}
	var dlgOpts []string
	for _, o := range list(d["choices"]) {
		m := obj(o)
		id := str(m["option_id"])
		dlgOpts = append(dlgOpts, id)
		next := str(m["next_dialogue_id"])
		if str(m["text_key"]) != want[id][0] || next != want[id][1] || m["affects_outcome"] != false {
			t.Errorf("dialogue option %v", m)
		}
		if r, ok := dialogues[next]; !ok || str(r["speaker_npc_id"]) != "npc_qh_05" {
			t.Errorf("response screen %s: %v", next, r)
		}
	}
	if !slices.Equal(objOpts, []string{"sq103_read", "sq103_sealed"}) || !slices.Equal(objOpts, dlgOpts) {
		t.Errorf("options objective %v dialogue %v", objOpts, dlgOpts)
	}
}

// Every objective names a configured map, NPC, monster or w01 interaction
// point; CFG-CHK-001, -008, -015 and the quest NPC service rule pass.
func TestP2D17References(t *testing.T) {
	quests, objectives, _, _ := p2d07Rows(t)
	monsters := byKey(t, table(t, "monster/monster_templates"), "id")
	npcs := byKey(t, table(t, "npc/npcs"), "id")
	points := p2d07MapPoints(t, "w01")
	for _, want := range p2d17Side {
		q := quests[want.id]
		if _, ok := npcs[want.npc]; !ok {
			t.Errorf("%s NPC %s not configured", want.id, want.npc)
		}
		for _, oid := range strs(q["objective_ids"]) {
			o := objectives[oid]
			for _, m := range strs(o["monster_ids"]) {
				if _, ok := monsters[m]; !ok {
					t.Errorf("%s monster %s not configured", oid, m)
				}
			}
			if str(o["event_type"]) == "INTERACT" &&
				(str(o["map_id"]) != "w01" || points[str(o["interact_marker_id"])] != "INTERACT") {
				t.Errorf("%s interaction point %v on %v is not a w01 INTERACT marker", oid, o["interact_marker_id"], o["map_id"])
			}
		}
	}
	rep := p2d07Report(t)
	for _, id := range []string{"CFG-CHK-001", "CFG-CHK-008", "CFG-CHK-015", "CFG-X-QUEST-NPC-SERVICE"} {
		l := p2d07Line(rep, id)
		if l.Status != check.StatusActive || l.Failed() {
			t.Errorf("%s: status %s findings %v", id, l.Status, l.Findings)
		}
	}
}

// The bundles take QS-C and QS-A (25 §3.1, by rules/econ), book to the
// QUEST-SIDE sub-account (25 §1.2), are at least half bound by value
// (08 §1) and record the rewards of later systems as awaiting entitlements.
func TestP2D17BundlesAtTheirTiers(t *testing.T) {
	quests, _, bundles, _ := p2d07Rows(t)
	ep := p2d07Econ(t)
	r, err := econ.StandardR(ep, "lianqi")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range p2d17Side {
		id := str(quests[want.id]["reward_bundle_id"])
		b, ok := bundles[id]
		if !ok {
			t.Errorf("%s bundle %q not configured", want.id, id)
			continue
		}
		if str(b["package_id"]) != want.pkg {
			t.Errorf("%s package %v, want %s", id, b["package_id"], want.pkg)
		}
		got, err := econ.QuestPackageReward(ep, build.Node(ival(t, b["node"])), econ.QuestPackageID(want.pkg))
		if err != nil {
			t.Fatal(err)
		}
		if got.Cultivation != want.cultivation || got.SpiritStone != want.stone || got.MaterialMilli != 0 {
			t.Errorf("%s by rules/econ %+v, want %d/%d and no material credit", want.pkg, got, want.cultivation, want.stone)
		}
		if ival(t, b["cultivation_new"]) != want.cultivation || ival(t, b["spirit_stone_new"]) != want.stone ||
			ival(t, b["material_new"]) != 0 || len(list(b["item_grants"])) != 0 || len(list(b["equipment_grants"])) != 0 {
			t.Errorf("%s amounts %v/%v/%v items %v equipment %v", id, b["cultivation_new"], b["spirit_stone_new"],
				b["material_new"], b["item_grants"], b["equipment_grants"])
		}
		if str(b["budget_id"]) != "BUD-QUEST/CULT-QUEST" || str(b["quest_sub_budget_id"]) != "QUEST-SIDE" ||
			str(b["period"]) != "CHARACTER_LIFETIME" || str(b["source_class"]) != "QUEST" ||
			str(b["bound_policy"]) != "BOUND" ||
			str(b["source_id"]) != want.id+"."+strings.ReplaceAll(strings.ToLower(want.pkg), "-", "_") ||
			ival(t, b["expected_claim_rate"]) != 7000 || ival(t, b["expected_eligible_accounts"]) <= 0 {
			t.Errorf("%s contract budget %v/%v period %v class %v bound %v source %v claim %v accounts %v", id,
				b["budget_id"], b["quest_sub_budget_id"], b["period"], b["source_class"], b["bound_policy"],
				b["source_id"], b["expected_claim_rate"], b["expected_eligible_accounts"])
		}
		vec := obj(b["budget_vector"])
		if ival(t, vec["cultivation"]) != want.cultivation*1000 || ival(t, vec["spirit_stone"]) != want.stone*1000 ||
			ival(t, vec["material"]) != 0 || ival(t, vec["equipment"]) != 0 {
			t.Errorf("%s budget_vector %v", id, vec)
		}
		// Value as the share of R_i of each component: cultivation is bound,
		// spirit stone is credited unbound (domain/reward).
		bound, unbound := want.cultivation*1000*1_000_000/r.Cultivation, want.stone*1000*1_000_000/r.SpiritStone
		if bound < unbound {
			t.Errorf("%s bound value %d < unbound %d (millionths of R_i)", id, bound, unbound)
		}
		var kinds []string
		for _, e := range list(b["entitlements"]) {
			kinds = append(kinds, str(obj(e)["entitlement_kind"]))
		}
		if !slices.Equal(kinds, want.entitlements) {
			t.Errorf("%s entitlements %v, want %v", id, kinds, want.entitlements)
		}
	}
	if _, err := reward.BindRules(snap(t), ep, p2d07Item(t)); err != nil {
		t.Errorf("reward domain does not bind the side bundles: %v", err)
	}
}

// The two side bundles are accepted by the reward ledger on QUEST-SIDE
// (econ.CheckBundle) for the release batch spending the realm's stay.
func TestP2D17SideWithinLedger(t *testing.T) {
	quests, _, bundles, _ := p2d07Rows(t)
	ep := p2d07Econ(t)
	realm := build.RealmID("lianqi")
	var stay int64
	for _, r := range ep.Realms {
		if r.Realm == realm {
			stay = r.StayMilliHours
		}
	}
	var state econ.LedgerState
	for i, want := range p2d17Side {
		b := bundles[str(quests[want.id]["reward_bundle_id"])]
		vec := obj(b["budget_vector"])
		accounts := ival(t, b["expected_eligible_accounts"])
		if i == 0 {
			state = econ.NewLedgerState(map[build.RealmID]int64{realm: accounts * stay})
		}
		res, err := econ.CheckBundle(ep, econ.Bundle{ID: str(b["id"]), BudgetID: econ.BudgetID(str(b["budget_id"])),
			QuestSub: econ.SubBudgetID(str(b["quest_sub_budget_id"])), Realm: realm,
			Vector: econ.RewardVector{Cultivation: ival(t, vec["cultivation"]), SpiritStone: ival(t, vec["spirit_stone"]),
				Material: ival(t, vec["material"]), Equipment: ival(t, vec["equipment"])},
			ExpectedEligibleAccounts: accounts, ExpectedClaimRate: num.BPS(ival(t, b["expected_claim_rate"]))}, state)
		if err != nil {
			t.Fatalf("%s: %v", want.id, err)
		}
		if !res.Accepted {
			t.Errorf("%s rejected by the reward ledger: %+v", want.id, res.Violations)
		}
		state = res.State
	}
}

// Dialogue keys A01, M01, C01, P01 and SQ103's O01/O02, R01/R02 present on
// the quest and unique over all quests (03_content/11 §7.1 subset); every
// key a dialogue row or objective uses is one of its quest's keys.
func TestP2D17DialogueKeys(t *testing.T) {
	quests, objectives, _, dialogues := p2d07Rows(t)
	seen := map[string]string{}
	for qid, q := range quests {
		for _, k := range strs(q["dialogue_keys"]) {
			if prev, dup := seen[k]; dup {
				t.Errorf("dialogue key %s in %s and %s", k, prev, qid)
			}
			seen[k] = qid
		}
	}
	for _, want := range p2d17Side {
		var keys []string
		for _, s := range want.dialogueKeys {
			keys = append(keys, "loc.dialogue."+want.id+"."+s)
		}
		if got := strs(quests[want.id]["dialogue_keys"]); !slices.Equal(got, keys) {
			t.Errorf("%s dialogue_keys %v, want %v", want.id, got, keys)
		}
	}
	for id, d := range dialogues {
		if !strings.HasPrefix(id, "dlg_sq10") {
			continue
		}
		qid := strings.Split(id, "_")[1]
		for _, k := range append([]string{str(d["text_key"])}, p2d07ChoiceKeys(d)...) {
			// P2-D19: the confirm-only screens reuse the chapter's 点头示意 button
			// (总指挥 2026-12-28, ISS-368).
			if k == "loc.dialogue.ch1.nod" {
				continue
			}
			if seen[k] != qid {
				t.Errorf("dialogue %s key %s is not a key of %s", id, k, qid)
			}
		}
	}
	for id, o := range objectives {
		if !strings.HasPrefix(id, "obj_sq10") || str(o["hint_key"]) == "" {
			continue
		}
		if qid := strings.Split(id, "_")[1]; seen[str(o["hint_key"])] != qid {
			t.Errorf("objective %s hint %v is not a key of %s", id, o["hint_key"], qid)
		}
	}
}

// P2-B21 (ISS-343): SQ103 runs in order, letters (any order among the
// three) → stele → receipt (03_content/08 §2), and the formal snapshot
// passes the prerequisite check; no other formal objective has
// prerequisites.
func TestP2B21SQ103ObjectivesInOrder(t *testing.T) {
	_, objectives, _, _ := p2d07Rows(t)
	want := map[string][]string{
		"obj_sq103_deliver": {"obj_sq103_letter_1", "obj_sq103_letter_2", "obj_sq103_letter_3"},
		"obj_sq103_receipt": {"obj_sq103_deliver"},
	}
	// P2-D18: SQ102 and SQ107 run in order too (TestP2D18SideQuestsMatchDesign).
	for _, q := range p2d18Side {
		for id, pre := range q.prereqs {
			want[id] = pre
		}
	}
	// P2-D19: SQ105 and SQ106 too (TestP2D19SideQuestsMatchDesign).
	for _, q := range p2d19Side {
		for id, pre := range q.prereqs {
			want[id] = pre
		}
	}
	for id, o := range objectives {
		if got := strs(o["prerequisite_objective_ids"]); !slices.Equal(got, want[id]) {
			t.Errorf("%s prerequisites %v, want %v", id, got, want[id])
		}
	}
	qr, err := quest.BindRules(snap(t))
	if err != nil {
		t.Fatalf("quest domain does not bind: %v", err)
	}
	q, _ := qr.Quest("sq103")
	if !slices.Equal(q.Objectives[4].Spec.Prereqs, want["obj_sq103_receipt"]) {
		t.Errorf("bound receipt spec %+v", q.Objectives[4].Spec)
	}
}
