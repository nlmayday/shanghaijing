package formal

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P2-D07: main quest chapter 1 (02_requirements/14 §8.1; 25 §1, §1.2, §3
// rows MQ101–MQ106; 03_content/09 §1, §2, §7; 06_data/04 §9.1, §9.2).

// p2d07Quest is the design row of one chapter-1 quest: the prerequisite
// (chain order of 14 §8.1), the accept and submit NPCs (03_content/09 §2
// speakers of the A and C lines; 24 §4), the objective types (14 §8.1 core
// objective), the package and node (25 §3) and the fixed extras.
type p2d07Quest struct {
	id, prereq, acceptNPC, submitNPC string
	objectives                       []string // event_type of each objective, configuration order
	pkg                              string
	node                             int64
	items                            map[string]int64 // item_grants: template → amount
	slot                             string           // equipment_grants slot ("" none)
	entitlement                      string           // entitlements kind ("" none)
	worldEffects                     []string
}

var p2d07Chapter = []p2d07Quest{
	{id: "mq101", acceptNPC: "npc_qh_01", submitNPC: "npc_qh_01", objectives: []string{"CHOICE"}, pkg: "QR-E", node: 1,
		items: map[string]int64{"item_xinglu_jade": 1}, slot: "weapon"},
	{id: "mq102", prereq: "mq101", acceptNPC: "npc_qh_01", submitNPC: "npc_wl_02",
		objectives: []string{"INTERACT", "INTERACT", "INTERACT"}, pkg: "QR-L", node: 1,
		items: map[string]int64{"item_hp_potion_t1": 2}},
	{id: "mq103", prereq: "mq102", acceptNPC: "npc_qh_04", submitNPC: "npc_qh_04", objectives: []string{"VISIT", "KILL"},
		pkg: "QR-E", node: 2, slot: "robe"},
	{id: "mq104", prereq: "mq103", acceptNPC: "npc_qh_02", submitNPC: "npc_qh_02", objectives: []string{"CHOICE"},
		pkg: "QR-L", node: 2, entitlement: "NATAL_SOUL"},
	{id: "mq105", prereq: "mq104", acceptNPC: "npc_qm_02", submitNPC: "npc_qm_02", objectives: []string{"KILL", "MECHANIC"},
		pkg: "QR-S", node: 3, entitlement: "CODEX"},
	{id: "mq106", prereq: "mq105", acceptNPC: "npc_qh_01", submitNPC: "npc_qh_01",
		objectives: []string{"INTERACT", "INTERACT", "INTERACT"}, pkg: "QR-F", node: 4, entitlement: "COSMETIC",
		worldEffects: []string{"NAV_UNLOCK_HEISHUI"}},
}

// p2d07ClaimRate is expected_claim_rate of 25 §1.2 (bps).
var p2d07ClaimRate = map[string]int64{"QR-L": 8500, "QR-S": 8500, "QR-E": 8000, "QR-F": 7500}

func p2d07Rows(t *testing.T) (quests, objectives, bundles, dialogues map[string]map[string]any) {
	t.Helper()
	return byKey(t, table(t, "quest/quests"), "quest_id"), byKey(t, table(t, "quest/objectives"), "id"),
		byKey(t, table(t, "quest/reward_bundles"), "id"), byKey(t, table(t, "quest/dialogue_refs"), "id")
}

// MQ101–MQ106: prerequisite chain, objectives, NPCs, package type and
// fixed extras as in the design tables.
func TestP2D07ChapterOneMatchesDesign(t *testing.T) {
	quests, objectives, bundles, _ := p2d07Rows(t)
	for _, want := range p2d07Chapter {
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
		if str(q["type"]) != "MAIN" || str(q["abandon"]) != "NOT_ALLOWED" || str(q["status"]) != "active" {
			t.Errorf("%s type %v abandon %v status %v", want.id, q["type"], q["abandon"], q["status"])
		}
		if str(q["accept_npc_id"]) != want.acceptNPC || str(q["submit_npc_id"]) != want.submitNPC {
			t.Errorf("%s accept %v submit %v, want %s %s", want.id, q["accept_npc_id"], q["submit_npc_id"], want.acceptNPC, want.submitNPC)
		}
		if got := strs(q["world_state_effects"]); !slices.Equal(got, want.worldEffects) {
			t.Errorf("%s world_state_effects %v, want %v", want.id, got, want.worldEffects)
		}
		var types []string
		for _, oid := range strs(q["objective_ids"]) {
			types = append(types, str(objectives[oid]["event_type"]))
		}
		if !slices.Equal(types, want.objectives) {
			t.Errorf("%s objective types %v, want %v", want.id, types, want.objectives)
		}
		b, ok := bundles[str(q["reward_bundle_id"])]
		if !ok {
			t.Errorf("%s reward bundle %v not configured", want.id, q["reward_bundle_id"])
			continue
		}
		p2d07CheckBundle(t, want, b)
	}
}

func p2d07CheckBundle(t *testing.T, want p2d07Quest, b map[string]any) {
	t.Helper()
	if str(b["package_id"]) != want.pkg || ival(t, b["node"]) != want.node {
		t.Errorf("%s bundle package %v node %v, want %s %d", want.id, b["package_id"], b["node"], want.pkg, want.node)
	}
	items := map[string]int64{}
	for _, g := range list(b["item_grants"]) {
		m := obj(g)
		items[str(m["item_id"])] = ival(t, m["amount"])
		if str(m["binding"]) != "CHARACTER" {
			t.Errorf("%s item %v not character-bound", want.id, m["item_id"])
		}
	}
	if len(items) != len(want.items) {
		t.Errorf("%s item grants %v, want %v", want.id, items, want.items)
	}
	for k, v := range want.items {
		if items[k] != v {
			t.Errorf("%s item %s × %d, want %d", want.id, k, items[k], v)
		}
	}
	eq := list(b["equipment_grants"])
	switch {
	case want.slot == "" && len(eq) != 0:
		t.Errorf("%s has equipment grants %v", want.id, eq)
	case want.slot != "":
		if len(eq) != 1 || str(obj(eq[0])["slot_id"]) != want.slot || str(obj(eq[0])["binding"]) != "CHARACTER" {
			t.Errorf("%s equipment grants %v, want one bound %s", want.id, eq, want.slot)
		} else if g := obj(obj(eq[0])["tutorial_gen"]); ival(t, g["node"]) != want.node || str(g["quality_id"]) != "ling" ||
			ival(t, g["aptitude_bps"]) != 10000 || ival(t, g["affix_count"]) != 1 || ival(t, g["affix_tier"]) != 1 {
			// 25 §1.1: 灵品表现、资质 1.00、固定 1 条 T1 合格词条.
			t.Errorf("%s tutorial_gen %v", want.id, g)
		}
	}
	ents := list(b["entitlements"])
	switch {
	case want.entitlement == "" && len(ents) != 0:
		t.Errorf("%s has entitlements %v", want.id, ents)
	case want.entitlement != "" && (len(ents) != 1 || str(obj(ents[0])["entitlement_kind"]) != want.entitlement):
		t.Errorf("%s entitlements %v, want one %s", want.id, ents, want.entitlement)
	}
}

// MQ101's weapon is the tutorial's: first_only, the same generation as
// bundle_tutorial_weapon (14 §7.2, P2-B15 不重复发放).
func TestP2D07MQ101WeaponIsTheTutorialWeapon(t *testing.T) {
	_, _, bundles, _ := p2d07Rows(t)
	mq, tut := list(bundles["bundle_mq101"]["equipment_grants"]), list(bundles["bundle_tutorial_weapon"]["equipment_grants"])
	if len(mq) != 1 || len(tut) != 1 {
		t.Fatalf("equipment grants mq101 %v tutorial %v", mq, tut)
	}
	a, b := obj(mq[0]), obj(tut[0])
	if a["first_only"] != true || str(a["class_rule"]) != "CLASS_WEAPON" || str(a["slot_id"]) != str(b["slot_id"]) {
		t.Errorf("mq101 weapon %v, tutorial %v", a, b)
	}
}

// Every objective names a configured map, NPC, monster, landmark or
// interaction point; the prerequisite graph has no cycle; the quest
// domain binds the data (CFG-CHK-001, CFG-CHK-008 for the stage scope).
func TestP2D07ReferencesAndGraph(t *testing.T) {
	quests, objectives, _, _ := p2d07Rows(t)
	monsters := byKey(t, table(t, "monster/monster_templates"), "id")
	landmarks := byKey(t, table(t, "world/landmarks"), "id")
	npcs := byKey(t, table(t, "npc/npcs"), "id")
	points := p2d07MapPoints(t, "w01")
	for _, want := range p2d07Chapter {
		q := quests[want.id]
		for _, n := range []string{str(q["accept_npc_id"]), str(q["submit_npc_id"])} {
			if _, ok := npcs[n]; !ok {
				t.Errorf("%s NPC %s not configured", want.id, n)
			}
		}
		for _, oid := range strs(q["objective_ids"]) {
			o := objectives[oid]
			for _, m := range strs(o["monster_ids"]) {
				if _, ok := monsters[m]; !ok {
					t.Errorf("%s monster %s not configured", oid, m)
				}
			}
			if lm := str(o["landmark_id"]); lm != "" {
				if _, ok := landmarks[lm]; !ok {
					t.Errorf("%s landmark %s not configured", oid, lm)
				}
			}
			if mk := str(o["interact_marker_id"]); mk != "" && points[mk] != "INTERACT" {
				t.Errorf("%s interaction point %s is %q in w01, want INTERACT", oid, mk, points[mk])
			}
		}
	}
	qr, err := quest.BindRules(snap(t))
	if err != nil {
		t.Fatalf("quest domain does not bind the chapter: %v", err)
	}
	for _, want := range p2d07Chapter {
		if _, ok := qr.Quest(want.id); !ok {
			t.Errorf("quest domain has no %s", want.id)
		}
	}
	rep := p2d07Report(t)
	for _, id := range []string{"CFG-CHK-001", "CFG-CHK-008", "CFG-CHK-015"} {
		l := p2d07Line(rep, id)
		if l.Status != check.StatusActive || l.Failed() {
			t.Errorf("%s: status %s findings %v", id, l.Status, l.Findings)
		}
	}
}

// p2d07MapPoints maps every marker ID of a map source to its marker type.
func p2d07MapPoints(t *testing.T, mapID string) map[string]string {
	t.Helper()
	f, err := os.Open(filepath.Join(repoData, "maps", mapID, "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		id, ok := p2d07Field(line, "id")
		if !ok {
			continue
		}
		typ, _ := p2d07Field(line, "marker_type")
		out[id] = typ
	}
	return out
}

// p2d07Field reads "key: value" from a flow-style YAML line.
func p2d07Field(line, key string) (string, bool) {
	i := strings.Index(line, "{"+key+": ")
	if i < 0 {
		i = strings.Index(line, " "+key+": ")
		if i < 0 {
			return "", false
		}
		i++
	} else {
		i++
	}
	rest := line[i+len(key)+2:]
	end := strings.IndexAny(rest, ",}")
	if end < 0 {
		return "", false
	}
	return strings.TrimSpace(rest[:end]), true
}

func p2d07Report(t *testing.T) check.Report {
	t.Helper()
	dir := filepath.Join(repoData, "schema")
	reg, err := schema.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	targets, machines, err := check.LoadSupport(dir)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := check.LoadScope(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &check.Context{Snap: snap(t), Schemas: reg, Targets: targets, StateMachines: machines, Scope: scope}
	return check.Default().Run(ctx, nil)
}

func p2d07Line(rep check.Report, id string) check.Result {
	for _, r := range rep.Results {
		if r.ID == id {
			return r
		}
	}
	return check.Result{}
}

// MQ106 has the personal-investigation alternative (14 §8.1) with the
// system hint D_MQ106_M01 (03_content/09 §2), and no rare pool reward.
func TestP2D07MQ106PersonalInvestigation(t *testing.T) {
	quests, objectives, bundles, _ := p2d07Rows(t)
	q := quests["mq106"]
	hinted := false
	for _, oid := range strs(q["objective_ids"]) {
		o := objectives[oid]
		if str(o["alternative_for"]) == "" {
			t.Errorf("%s is not marked as the personal-investigation alternative", oid)
		}
		if str(o["hint_key"]) == "loc.dialogue.mq106.m01" {
			hinted = true
		}
	}
	if !hinted {
		t.Error("no MQ106 alternative objective carries the system hint loc.dialogue.mq106.m01")
	}
	if !slices.Contains(strs(q["dialogue_keys"]), "loc.dialogue.mq106.m01") {
		t.Error("mq106 dialogue_keys lack loc.dialogue.mq106.m01")
	}
	b := bundles[str(q["reward_bundle_id"])]
	if ival(t, b["rare_asset_count"]) != 0 {
		t.Errorf("mq106 bundle grants rare assets: %v", b["rare_asset_count"])
	}
}

// CFG-CHK-015 fields of every chapter bundle (25 §1.2; 06_data/04 §9.2),
// and the stated amounts equal the package formula (rules/econ).
func TestP2D07BundlesPublishable(t *testing.T) {
	quests, _, bundles, _ := p2d07Rows(t)
	ep := p2d07Econ(t)
	var credit, granted int64
	for _, want := range p2d07Chapter {
		id := str(quests[want.id]["reward_bundle_id"])
		b := bundles[id]
		if str(b["budget_id"]) != "BUD-QUEST/CULT-QUEST" || str(b["quest_sub_budget_id"]) != "QUEST-MAIN" ||
			str(b["period"]) != "CHARACTER_LIFETIME" || str(b["source_class"]) != "QUEST" ||
			str(b["source_id"]) != want.id+"."+strings.ReplaceAll(strings.ToLower(want.pkg), "-", "_") {
			t.Errorf("%s budget %v/%v period %v class %v source %v", id, b["budget_id"], b["quest_sub_budget_id"],
				b["period"], b["source_class"], b["source_id"])
		}
		if n, _ := b["expected_eligible_accounts"].(int64); n <= 0 {
			t.Errorf("%s expected_eligible_accounts %v", id, b["expected_eligible_accounts"])
		}
		if r, _ := b["expected_claim_rate"].(int64); r != p2d07ClaimRate[want.pkg] {
			t.Errorf("%s expected_claim_rate %v, want %d", id, b["expected_claim_rate"], p2d07ClaimRate[want.pkg])
		}
		got, err := econ.QuestPackageReward(ep, build.Node(want.node), econ.QuestPackageID(want.pkg))
		if err != nil {
			t.Fatal(err)
		}
		pieces, err := econ.ChapterMaterialGrant(credit, granted, got.MaterialMilli)
		if err != nil {
			t.Fatal(err)
		}
		credit, granted = credit+got.MaterialMilli, granted+pieces
		if ival(t, b["cultivation_new"]) != got.Cultivation || ival(t, b["spirit_stone_new"]) != got.SpiritStone ||
			ival(t, b["material_new"]) != pieces || ival(t, b["equipment_expected_value"]) != 0 {
			t.Errorf("%s amounts %v/%v/%v/%v, want %d/%d/%d/0", id, b["cultivation_new"], b["spirit_stone_new"],
				b["material_new"], b["equipment_expected_value"], got.Cultivation, got.SpiritStone, pieces)
		}
		vec := obj(b["budget_vector"])
		if ival(t, vec["cultivation"]) != got.Cultivation*1000 || ival(t, vec["spirit_stone"]) != got.SpiritStone*1000 ||
			ival(t, vec["material"]) != got.MaterialMilli || ival(t, vec["equipment"]) != 0 {
			t.Errorf("%s budget_vector %v (thousandths of cultivation, stone, material, equipment)", id, vec)
		}
	}
	if _, err := reward.BindRules(snap(t), ep, p2d07Item(t)); err != nil {
		t.Errorf("reward domain does not bind the chapter bundles: %v", err)
	}
}

func p2d07Econ(t *testing.T) econ.Params {
	t.Helper()
	b := bind.Bind(snap(t))
	if b.Econ.Err != nil {
		t.Fatal(b.Econ.Err)
	}
	return b.Econ.Params
}

func p2d07Item(t *testing.T) item.Params {
	t.Helper()
	b := bind.Bind(snap(t))
	if b.Item.Err != nil {
		t.Fatal(b.Item.Err)
	}
	return b.Item.Params
}

// The chapter's six bundles together stay within the chapter budget
// 1.5R_i per component (14 §6 区域章节总计) and are accepted one after
// another by the P0 reward ledger (econ.CheckBundle, QUEST-MAIN).
func TestP2D07ChapterWithinBudget(t *testing.T) {
	quests, _, bundles, _ := p2d07Rows(t)
	ep := p2d07Econ(t)
	realm := build.RealmID("lianqi")
	var row econ.RealmRow
	for _, r := range ep.Realms {
		if r.Realm == realm {
			row = r
		}
	}
	var total econ.RewardVector
	var accounts int64
	type booked struct {
		b econ.Bundle
	}
	var list []booked
	for _, want := range p2d07Chapter {
		b := bundles[str(quests[want.id]["reward_bundle_id"])]
		if n := build.Node(want.node); n < row.FirstNode || n > row.LastNode {
			t.Fatalf("%s node %d outside %s", want.id, want.node, realm)
		}
		vec := obj(b["budget_vector"])
		v := econ.RewardVector{Cultivation: ival(t, vec["cultivation"]), SpiritStone: ival(t, vec["spirit_stone"]),
			Material: ival(t, vec["material"]), Equipment: ival(t, vec["equipment"])}
		total = econ.RewardVector{Cultivation: total.Cultivation + v.Cultivation, SpiritStone: total.SpiritStone + v.SpiritStone,
			Material: total.Material + v.Material, Equipment: total.Equipment + v.Equipment}
		accounts = ival(t, b["expected_eligible_accounts"])
		list = append(list, booked{econ.Bundle{ID: str(b["id"]), BudgetID: econ.BudgetID(str(b["budget_id"])),
			QuestSub: econ.SubBudgetID(str(b["quest_sub_budget_id"])), Realm: realm, Vector: v,
			ExpectedEligibleAccounts: accounts, ExpectedClaimRate: num.BPS(ival(t, b["expected_claim_rate"]))}})
	}
	r, err := econ.StandardR(ep, realm)
	if err != nil {
		t.Fatal(err)
	}
	limit := r.Scale(3, 2)
	if total.Cultivation > limit.Cultivation || total.SpiritStone > limit.SpiritStone || total.Material > limit.Material ||
		total.Equipment > limit.Equipment {
		t.Errorf("chapter 1 total %+v over 1.5R_i %+v", total, limit)
	}
	// Server view: the release batch's accounts each spend the realm's stay.
	state := econ.NewLedgerState(map[build.RealmID]int64{realm: accounts * row.StayMilliHours})
	for _, x := range list {
		res, err := econ.CheckBundle(ep, x.b, state)
		if err != nil {
			t.Fatalf("%s: %v", x.b.ID, err)
		}
		if !res.Accepted {
			t.Errorf("%s rejected by the reward ledger: %+v", x.b.ID, res.Violations)
		}
		state = res.State
	}
	t.Logf("chapter 1 total %+v, 1.5R_i %+v (thousandths)", total, limit)
}

// The 24 dialogue keys of chapter 1 (03_content/09 §2): present, unique,
// each quest with an accept, a progress-or-system and a completion line;
// every line in the copy list at most 70 characters.
func TestP2D07DialogueKeys(t *testing.T) {
	quests, _, _, dialogues := p2d07Rows(t)
	copyText := p2d07CopyList(t)
	seen := map[string]string{}
	total := 0
	for _, want := range p2d07Chapter {
		keys := strs(quests[want.id]["dialogue_keys"])
		kinds := map[byte]bool{}
		for _, k := range keys {
			total++
			if prev, dup := seen[k]; dup {
				t.Errorf("dialogue key %s in %s and %s", k, prev, want.id)
			}
			seen[k] = want.id
			if !strings.HasPrefix(k, "loc.dialogue."+want.id+".") {
				t.Errorf("%s key %s outside its quest", want.id, k)
				continue
			}
			kinds[k[len(k)-3]] = true
			text, ok := copyText[k]
			switch {
			case !ok:
				t.Errorf("%s has no line in docs/tasks/P2/d07-dialogue-keys.md", k)
			case utf8.RuneCountInString(text) > 70:
				t.Errorf("%s is %d characters, over 70", k, utf8.RuneCountInString(text))
			}
		}
		if !kinds['a'] || !(kinds['m'] || kinds['s']) || !kinds['c'] {
			t.Errorf("%s dialogue keys %v lack an accept, progress/system or completion line", want.id, keys)
		}
	}
	if total != 24 {
		t.Errorf("chapter 1 has %d dialogue keys, want 24", total)
	}
	for id, d := range dialogues {
		// The copy list covers chapter 1 only; side quests (P2-D17) keep
		// their own key test (p2d17_test.go).
		if !strings.HasPrefix(id, "dlg_mq") {
			continue
		}
		for _, k := range append([]string{str(d["text_key"])}, p2d07ChoiceKeys(d)...) {
			if _, ok := copyText[k]; !ok {
				t.Errorf("dialogue %s key %s has no line in the copy list", id, k)
			}
		}
	}
}

func p2d07ChoiceKeys(d map[string]any) []string {
	var out []string
	for _, c := range list(d["choices"]) {
		out = append(out, str(obj(c)["text_key"]))
	}
	return out
}

// p2d07CopyList reads the key → Chinese text table the frontend copies
// into its text table (docs/tasks/P2/d07-dialogue-keys.md).
func p2d07CopyList(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoData, "..", "docs", "tasks", "P2", "d07-dialogue-keys.md"))
	if err != nil {
		t.Fatalf("copy list: %v", err)
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 4 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(cells[1]), "`")
		if !strings.HasPrefix(key, "loc.") {
			continue
		}
		if _, dup := out[key]; dup {
			t.Errorf("copy list has %s twice", key)
		}
		out[key] = strings.TrimSpace(cells[len(cells)-2])
	}
	return out
}

// The five forced steps and the three skippable tutorials carry trigger,
// input gate, hint, timeout, recovery and telemetry (14 §7.2, §7.3, §15);
// the tutorial domain binds them.
func TestP2D07TutorialSteps(t *testing.T) {
	steps := table(t, "quest/tutorial_steps")
	forced, optional := 0, map[string]bool{}
	for _, s := range steps {
		for _, k := range []string{"trigger", "input_gate", "hint_key", "recovery", "telemetry_event"} {
			if str(s[k]) == "" {
				t.Errorf("step %v has no %s", s["id"], k)
			}
		}
		if _, ok := s["timeout_ms"]; !ok {
			t.Errorf("step %v has no timeout_ms", s["id"])
		}
		if str(s["mode"]) == "FORCED" {
			forced++
		} else {
			optional[str(s["flow_id"])] = true
		}
	}
	if forced != 5 || len(optional) != 3 {
		t.Errorf("forced steps %d, optional tutorials %v; want 5 and 3", forced, optional)
	}
	if _, err := tutorial.BindRules(snap(t)); err != nil {
		t.Errorf("tutorial domain does not bind: %v", err)
	}
}

// Rewards whose system ships later (本命魂、图鉴、外观) are entitlements
// (AWAITING_SYSTEM on submit, P2-B14), not items.
func TestP2D07AwaitingSystemRewards(t *testing.T) {
	_, _, bundles, _ := p2d07Rows(t)
	want := map[string]string{"bundle_mq104": "NATAL_SOUL", "bundle_mq105": "CODEX", "bundle_mq106": "COSMETIC"}
	for id, kind := range want {
		ents := list(bundles[id]["entitlements"])
		if len(ents) != 1 || str(obj(ents[0])["entitlement_kind"]) != kind || str(obj(ents[0])["entitlement_ref"]) == "" {
			t.Errorf("%s entitlements %v, want one %s", id, ents, kind)
		}
	}
	if b := bundles["bundle_mq104"]; len(list(b["item_grants"])) != 0 || len(list(b["equipment_grants"])) != 0 {
		t.Errorf("mq104 grants items besides the natal soul entitlement: %v %v", b["item_grants"], b["equipment_grants"])
	}
}

// A forced kill step must point the player back to where its targets live:
// after a death the player respawns at the hub with no target in sight
// (frontend playtest 2026-12-25), so the step carries a WORLD highlight on
// a map marker near the targets' spawn band.
func TestTutorialKillStepsPointToTheirTargets(t *testing.T) {
	for _, s := range table(t, "quest/tutorial_steps") {
		if str(s["mode"]) != "FORCED" || len(strs(s["target_monster_ids"])) == 0 {
			continue
		}
		if !slices.Contains(strs(s["highlights"]), "WORLD") || len(strs(s["world_marker_ids"])) == 0 || str(s["map_id"]) == "" {
			t.Errorf("forced kill step %v has no WORLD marker toward its targets", s["id"])
		}
	}
}

// The forced tutorial is live, so the interim starting weapon (ISS-305①)
// is withdrawn: the weapon comes from tutorial step 3 (source QUEST) and a
// new character must not also hold a STARTER copy (frontend playtest
// 2026-12-25: two weapons, the tooltip showed 出生装备).
func TestStartingBundleWithdrawnOnceTheTutorialIsLive(t *testing.T) {
	for _, c := range table(t, "class/classes") {
		if b := str(c["starting_bundle_id"]); b != "" {
			t.Errorf("class %v still has starting bundle %s", c["class_id"], b)
		}
	}
}

// Equipping is refused in combat (pk/scene_rules equip_change_in_combat),
// so the equip step leads the player away from the tutorial foxes with a
// WORLD marker (controller 2026-12-25, option A: no rule exception).
func TestEquipStepLeadsOutOfCombat(t *testing.T) {
	for _, s := range table(t, "quest/tutorial_steps") {
		if str(s["completion"]) != "EQUIP_SUCCESS" {
			continue
		}
		if !slices.Contains(strs(s["highlights"]), "WORLD") || len(strs(s["world_marker_ids"])) == 0 || str(s["map_id"]) == "" {
			t.Errorf("equip step %v has no WORLD marker leading out of combat", s["id"])
		}
	}
}
