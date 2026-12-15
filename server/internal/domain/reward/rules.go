package reward

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Configuration read by the domain.
const (
	BundlesTable       = "quest/reward_bundles"
	itemTemplatesTable = "item/item_templates"
	equipTemplates     = "item/equipment_templates"
	refineTable        = "prod/refine_material"
	currenciesTable    = "eco/currencies"
	classesTable       = "class/classes"
	qualifiedTable     = "combat/builds/qualified_affix_rule"
	// capacityRef is the reward stash size (15 §9.1: 50 entries).
	capacityRef = "param:ACCOUNT-INVENTORY-RULES-V1/reward_stash.capacity_count"
	// stoneRow is the eco/currencies row of the spirit stone.
	stoneRow = "spirit_stone"
)

// Containers a grant may go to (item_grants.delivery).
const (
	ContainerBag      = "BAG"
	ContainerQuestBag = "QUEST_BAG"
)

// Source is the part of a configuration snapshot the binder reads
// (*gamedata.Snapshot implements it).
type Source interface {
	ActiveRows(table string) []map[string]any
	ResolveParam(ref string) (gamedata.Param, error)
}

// ItemGrant is one stack grant of a bundle (item_grants).
type ItemGrant struct {
	Template  string `json:"template"`
	Amount    int64  `json:"amount"`
	Container string `json:"container"` // BAG or QUEST_BAG
}

// EquipGrant is one QR-E tutorial piece of a bundle (equipment_grants with
// tutorial_gen; 25 §1.1): the slot's G0 template of the generation node's
// realm, the class's for a class weapon.
type EquipGrant struct {
	Slot        build.SlotID `json:"slot"`
	ClassWeapon bool         `json:"class_weapon"`
	FirstOnly   bool         `json:"first_only"`
	Node        build.Node   `json:"node"`
	Grade       build.Grade  `json:"grade"`
	Aptitude    num.BPS      `json:"aptitude_bps"`
	AffixCount  int          `json:"affix_count"`
	AffixTier   int          `json:"affix_tier"`
}

// Awaiting is a reward whose system ships after this phase (本命魂、图鉴、
// 外观、称号): only its entitlement is recorded (AWAITING_SYSTEM).
type Awaiting struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

// Bundle is one bound reward bundle. It holds generation inputs only (no
// computed attributes), and is what a quest instance freezes at accept as
// its reward snapshot (snapshot.go).
type Bundle struct {
	ID      string `json:"id"`
	NameKey string `json:"name_key"`
	Version int64  `json:"version"`
	// Package and Node are the main-quest package and its node; empty
	// Package for a bundle that states its amounts itself.
	Package econ.QuestPackageID `json:"package,omitempty"`
	Node    build.Node          `json:"node,omitempty"`
	// Cultivation and SpiritStone are the amounts one claim grants.
	Cultivation int64 `json:"cultivation"`
	SpiritStone int64 `json:"spirit_stone"`
	// MaterialMilli is the package's material credit; Chapter the major
	// realm of Node (one main chapter per major realm, 14 §8) and Material
	// that realm's refining material (prod/refine_material).
	MaterialMilli int64  `json:"material_milli,omitempty"`
	Chapter       string `json:"chapter,omitempty"`
	Material      string `json:"material,omitempty"`
	// CultAccount is the cultivation budget account of the entries.
	CultAccount string       `json:"cult_account"`
	Items       []ItemGrant  `json:"items,omitempty"`
	Equipment   []EquipGrant `json:"equipment,omitempty"`
	Awaiting    []Awaiting   `json:"awaiting,omitempty"`
}

type template struct {
	nameKey, icon, container string
	limit                    int64 // 1 for equipment
	equipment                bool
	slot                     build.SlotID
	realm                    build.RealmID
	classes                  []build.ClassID
}

// Rules are the bound bundles and what their grants need.
type Rules struct {
	bundles   map[string]Bundle // current version by bundle ID
	templates map[string]template
	materials map[build.RealmID]string // refining material of each realm
	stone     string
	capacity  int
	item      item.Params
	manuals   map[build.ClassID]string                    // first manual of each class
	qualified map[string]map[build.SlotID][]build.AffixID // manual → slot → families
}

// BindRules reads the reward bundles and the templates, materials and
// currencies their grants use. A main-quest package bundle whose stated
// cultivation or spirit stone differs from the formula (rules/econ) does
// not bind.
func BindRules(src Source, ep econ.Params, ip item.Params) (Rules, error) {
	r := Rules{bundles: map[string]Bundle{}, templates: bindTemplates(src), materials: map[build.RealmID]string{},
		item: ip, manuals: map[build.ClassID]string{}, qualified: map[string]map[build.SlotID][]build.AffixID{}}
	cp, err := src.ResolveParam(capacityRef)
	if err != nil {
		return Rules{}, fmt.Errorf("reward: %w", err)
	}
	if n, ok := cp.Value.(int64); ok && n > 0 {
		r.capacity = int(n)
	} else {
		return Rules{}, fmt.Errorf("reward: %s is %v", capacityRef, cp.Value)
	}
	for _, row := range src.ActiveRows(currenciesTable) {
		if str(row["id"]) == stoneRow {
			r.stone = stoneRow // wallets are keyed by the currencies row ID
		}
	}
	if r.stone == "" {
		return Rules{}, fmt.Errorf("reward: no %s currency", stoneRow)
	}
	r.bindBuilds(src)
	for _, row := range src.ActiveRows(refineTable) {
		r.materials[build.RealmID(str(row["realm"]))] = str(row["material_id"])
	}
	for _, row := range src.ActiveRows(BundlesTable) {
		b, err := r.bindBundle(row, ep, r.materials)
		if err != nil {
			return Rules{}, err
		}
		r.bundles[b.ID] = b
	}
	return r, nil
}

func bindTemplates(src Source) map[string]template {
	out := map[string]template{}
	for _, row := range src.ActiveRows(itemTemplatesTable) {
		c := ContainerBag
		if str(row["container"]) == "QUEST" {
			c = ContainerQuestBag
		}
		out[str(row["template_id"])] = template{nameKey: str(row["display_name_key"]), icon: str(row["icon_asset_id"]),
			container: c, limit: num64(row["stack_limit_count"])}
	}
	for _, row := range src.ActiveRows(equipTemplates) {
		t := template{nameKey: str(row["display_name_key"]), icon: str(row["icon_asset_id"]), container: ContainerBag,
			limit: 1, equipment: true, slot: build.SlotID(str(row["slot_id"])), realm: build.RealmID(str(row["realm_band"]))}
		for _, c := range strs(row["allowed_classes"]) {
			t.classes = append(t.classes, build.ClassID(c))
		}
		out[str(row["template_id"])] = t
	}
	return out
}

func (r *Rules) bindBuilds(src Source) {
	for _, row := range src.ActiveRows(classesTable) {
		if ms := strs(row["manual_ids"]); len(ms) > 0 {
			r.manuals[build.ClassID(str(row["class_id"]))] = ms[0]
		}
	}
	for _, row := range src.ActiveRows(qualifiedTable) {
		m := str(row["manual_id"])
		if r.qualified[m] == nil {
			r.qualified[m] = map[build.SlotID][]build.AffixID{}
		}
		for _, a := range strs(row["qualified_affix_ids"]) {
			slot := build.SlotID(str(row["slot_id"]))
			r.qualified[m][slot] = append(r.qualified[m][slot], build.AffixID(a))
		}
	}
}

func (r Rules) bindBundle(row map[string]any, ep econ.Params, materials map[build.RealmID]string) (Bundle, error) {
	b := Bundle{ID: str(row["id"]), NameKey: str(row["display_name_key"]), Version: num64(row["content_version"]),
		Package: econ.QuestPackageID(str(row["package_id"])), Node: build.Node(num64(row["node"])),
		Cultivation: num64(row["cultivation_new"]), SpiritStone: num64(row["spirit_stone_new"]),
		CultAccount: cultAccount(str(row["budget_id"]))}
	if b.Package != "" {
		if err := b.bindPackage(ep, materials); err != nil {
			return Bundle{}, err
		}
	}
	for _, x := range list(row["item_grants"]) {
		g := ItemGrant{Template: str(x["item_id"]), Amount: num64(x["amount"]), Container: ContainerBag}
		t, ok := r.templates[g.Template]
		if str(x["delivery"]) == "QUEST_CONTAINER" || t.container == ContainerQuestBag {
			g.Container = ContainerQuestBag
		}
		if !ok || t.equipment || g.Amount < 1 || t.limit < 1 {
			return Bundle{}, fmt.Errorf("reward: bundle %s: item grant %s is not a stack template", b.ID, g.Template)
		}
		b.Items = append(b.Items, g)
	}
	for _, x := range list(row["equipment_grants"]) {
		gen, _ := x["tutorial_gen"].(map[string]any)
		if gen == nil {
			return Bundle{}, fmt.Errorf("reward: bundle %s: equipment grant without tutorial_gen", b.ID)
		}
		b.Equipment = append(b.Equipment, EquipGrant{Slot: build.SlotID(str(x["slot_id"])),
			ClassWeapon: str(x["class_rule"]) == "CLASS_WEAPON", FirstOnly: x["first_only"] == true,
			Node: build.Node(num64(gen["node"])), Grade: build.Grade(str(gen["quality_id"])),
			Aptitude: num.BPS(num64(gen["aptitude_bps"])), AffixCount: int(num64(gen["affix_count"])),
			AffixTier: int(num64(gen["affix_tier"]))})
	}
	for _, x := range list(row["entitlements"]) {
		b.Awaiting = append(b.Awaiting, Awaiting{Kind: str(x["entitlement_kind"]), Ref: str(x["entitlement_ref"])})
	}
	return b, nil
}

// bindPackage computes a package bundle's amounts by the formula and
// checks the stated ones against it (25 §2: the formula is the authority).
func (b *Bundle) bindPackage(ep econ.Params, materials map[build.RealmID]string) error {
	got, err := econ.QuestPackageReward(ep, b.Node, b.Package)
	if err != nil {
		return fmt.Errorf("reward: bundle %s: %w", b.ID, err)
	}
	if got.Cultivation != b.Cultivation || got.SpiritStone != b.SpiritStone {
		return fmt.Errorf("reward: bundle %s: %s at node %d is %d cultivation / %d spirit stone, configured %d / %d",
			b.ID, b.Package, b.Node, got.Cultivation, got.SpiritStone, b.Cultivation, b.SpiritStone)
	}
	b.MaterialMilli = got.MaterialMilli
	if b.MaterialMilli == 0 {
		return nil
	}
	realm := realmOf(ep, b.Node)
	b.Chapter, b.Material = string(realm), materials[realm]
	if b.Material == "" {
		return fmt.Errorf("reward: bundle %s: no refining material of realm %q", b.ID, realm)
	}
	return nil
}

func realmOf(ep econ.Params, n build.Node) build.RealmID {
	for _, r := range ep.Realms {
		if n >= r.FirstNode && n <= r.LastNode {
			return r.Realm
		}
	}
	return ""
}

// cultAccount is the cultivation account of a budget ID such as
// BUD-QUEST/CULT-QUEST ("" without one).
func cultAccount(budget string) string {
	for i := range len(budget) {
		if budget[i] == '/' {
			return budget[i+1:]
		}
	}
	return ""
}

// Bundle returns a bound bundle.
func (r Rules) Bundle(id string) (Bundle, bool) {
	b, ok := r.bundles[id]
	return b, ok
}

// Ref is a bundle version's reference, as quest instances freeze it at
// accept (reward_version, <bundle>@<content_version>).
func (b Bundle) Ref() string { return b.ID + "@" + strconv.FormatInt(b.Version, 10) }

// Capacity is the reward stash size.
func (r Rules) Capacity() int { return r.capacity }

// equipTemplate is the template of a tutorial grant for a class: the
// slot's template of the generation node's realm (the class's for a class
// weapon); every template of the slot the class may wear is a "held" one
// for first_only.
func (r Rules) equipTemplate(g EquipGrant, class build.ClassID) (string, []string, error) {
	realm, err := r.realmOfNode(g.Node)
	if err != nil {
		return "", nil, err
	}
	var pick string
	var held []string
	ids := make([]string, 0, len(r.templates))
	for id := range r.templates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		t := r.templates[id]
		if !t.equipment || t.slot != g.Slot || (g.ClassWeapon && !slices.Contains(t.classes, class)) {
			continue
		}
		held = append(held, id)
		if t.realm == realm && pick == "" {
			pick = id
		}
	}
	if pick == "" {
		return "", nil, fmt.Errorf("reward: no %s template of realm %s for class %s", g.Slot, realm, class)
	}
	return pick, held, nil
}

func (r Rules) realmOfNode(n build.Node) (build.RealmID, error) {
	for _, a := range r.item.Anchors {
		if a.Node == n {
			return a.Realm, nil
		}
	}
	return "", fmt.Errorf("reward: node %d has no realm", n)
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func strs(v any) []string {
	l, _ := v.([]any)
	out := make([]string, 0, len(l))
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func list(v any) []map[string]any {
	l, _ := v.([]any)
	out := make([]map[string]any, 0, len(l))
	for _, x := range l {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func num64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case string:
		i, _ := strconv.ParseInt(n, 10, 64)
		return i
	}
	return 0
}
