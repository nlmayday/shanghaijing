package check

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// P2-D13: event source classification (CFG-X-EVENT-SOURCE) and the stage
// resource list reaching equipment templates, item templates and NPCs
// (CFG-CHK-011). Each rule has a wrong and a right sample.

const eventsHead = "registry_version: 1\nevents:\n"

func eventsFrom(t *testing.T, body string) *EventRegistry {
	t.Helper()
	r, err := ParseEvents([]byte(eventsHead + body))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func runEventSource(t *testing.T, r *EventRegistry) []Finding {
	t.Helper()
	c, ok := Default().Get(ExtraEventSource)
	if !ok {
		t.Fatalf("%s not registered", ExtraEventSource)
	}
	ctx := newFixture(t).context()
	ctx.Events = r
	if why := c.Requires(ctx); why != "" {
		t.Fatalf("disabled: %s", why)
	}
	return c.Run(ctx)
}

func TestP2D13EventSourceMissingRejected(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"instance created without source_type": {`
  - name: asset.instance.created
    type: BUSINESS
    producer: service
    subject: none
    fields:
      instance_id: {kind: string}
`, "source_type"},
		"source_type optional is no classification": {`
  - name: asset.instance.created
    type: BUSINESS
    producer: service
    subject: none
    fields:
      source_type: {kind: string, optional: true}
`, "source_type"},
		"wallet entry without source_class": {`
  - name: wallet.entry.posted
    type: BUSINESS
    producer: service
    subject: none
    fields:
      business_type: {kind: string}
      amount: {kind: int}
`, "source_class"},
		"cultivation without source": {`
  - name: progress.cultivation.changed
    type: BUSINESS
    producer: service
    subject: none
    fields:
      amount: {kind: int}
`, "source"},
		"instance destroyed without reason": {`
  - name: asset.instance.destroyed
    type: BUSINESS
    producer: service
    subject: none
    fields:
      instance_id: {kind: string}
`, "reason"},
		"source field of the wrong kind": {`
  - name: asset.instance.merged_in
    type: BUSINESS
    producer: service
    subject: none
    fields:
      source_type: {kind: int}
`, "source_type"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			mustFail(t, runEventSource(t, eventsFrom(t, c.body)), ExtraEventSource, c.want)
		})
	}
}

func TestP2D13EventSourcePresentPasses(t *testing.T) {
	r := eventsFrom(t, `
  - name: asset.instance.created
    type: BUSINESS
    producer: service
    subject: none
    fields:
      source_type: {kind: string}
  - name: wallet.entry.posted
    type: BUSINESS
    producer: service
    subject: none
    fields:
      source_class: {kind: string}
  - name: progress.cultivation.changed
    type: BUSINESS
    producer: service
    subject: none
    fields:
      source: {kind: string, enum: [KILL, QUEST]}
  - name: world.session.entered
    type: DOMAIN
    producer: world
    subject: character
    fields:
      map_id: {kind: string}
`)
	mustPass(t, runEventSource(t, r))
	if fs := runEventSource(t, r); len(fs) != 0 {
		t.Fatalf("findings on a clean registry:\n%s", findingsText(fs))
	}
}

func TestP2D13RepositoryEventsHaveSourceClass(t *testing.T) {
	r, err := LoadEvents(filepath.Join("..", "..", "telemetry", "events.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if fs := runEventSource(t, r); len(fs) != 0 {
		t.Fatalf("repository events:\n%s", findingsText(fs))
	}
}

func TestP2D13EventSourceDisabledWithoutRegistry(t *testing.T) {
	c, _ := Default().Get(ExtraEventSource)
	if why := c.Requires(newFixture(t).context()); why == "" {
		t.Fatal("check must say why it is off when no event registry is loaded")
	}
}

// ---- the stage resource list reaches equipment, items and NPCs ----

func d13Fixture(t *testing.T) (*fixture, Scope, map[string]string) {
	f := newFixture(t).use("item/equipment_templates", "item/item_templates", "npc/npcs")
	eq, it, np := f.row("item/equipment_templates", 0), f.row("item/item_templates", 0), f.row("npc/npcs", 0)
	eq["icon_asset_id"], eq["visible_asset_id"] = "EQP_D13EQ_DEFAULT_ICON_V001", "EQP_D13EQ_DEFAULT_SPRITE_V001"
	it["icon_asset_id"] = "EQP_D13IT_DEFAULT_ICON_V001"
	np["visual_id"] = "CHR_NPC_D13_BUST_V001"
	s := Scope{
		Stage:              "PX",
		EquipmentTemplates: []string{str(eq, "id")},
		ItemTemplates:      []string{str(it, "id")},
		Maps:               []ScopeMap{{ID: str(np, "map_id")}},
	}
	return f, s, map[string]string{"eq": "EQP_D13EQ_DEFAULT_ICON_V001", "it": "EQP_D13IT_DEFAULT_ICON_V001", "npc": "CHR_NPC_D13_BUST_V001"}
}

func d13Text(t *testing.T, f *fixture, s *Scope, res ...string) []Finding {
	t.Helper()
	s.Resources = res
	ctx := f.context()
	ctx.Scope, ctx.Text = s, ScopeTextCatalog(s)
	return checkText(ctx)
}

func TestP2D13ScopeReachesEquipItemsNPCs(t *testing.T) {
	f, s, ids := d13Fixture(t)
	fs := d13Text(t, f, &s)
	mustFail(t, fs, "CFG-CHK-011", "item/equipment_templates", ids["eq"])
	mustFail(t, fs, "CFG-CHK-011", "item/item_templates", ids["it"])
	mustFail(t, fs, "CFG-CHK-011", "npc/npcs", ids["npc"])
	all := d13Text(t, f, &s, ids["eq"], "EQP_D13EQ_DEFAULT_SPRITE_V001", ids["it"], ids["npc"])
	for _, x := range all {
		if strings.Contains(x.String(), "item/equipment_templates") || strings.Contains(x.String(), "item/item_templates") || strings.Contains(x.String(), "npc/npcs") {
			t.Fatalf("listed resources still reported: %s", x)
		}
	}
}

func TestP2D13OutOfScopeRowsNotChecked(t *testing.T) {
	f, s, ids := d13Fixture(t)
	s.EquipmentTemplates, s.ItemTemplates, s.Maps = nil, nil, nil
	for _, x := range d13Text(t, f, &s) {
		if strings.Contains(x.String(), ids["eq"]) || strings.Contains(x.String(), ids["it"]) || strings.Contains(x.String(), ids["npc"]) {
			t.Fatalf("row outside the scope list was checked: %s", x)
		}
	}
}

// The repository's own list names the P2 equipment (炼气, 筑基) and every
// item and NPC on its maps, and its resource list holds their icons.
func TestP2D13RepositoryScopeListsEquipItemsNPCs(t *testing.T) {
	s, err := LoadScope(repoSchema)
	if err != nil || s == nil {
		t.Fatalf("stage scope list: %v", err)
	}
	if len(s.EquipmentTemplates) != 22 {
		t.Errorf("%d equipment templates in scope, want 22 (炼气 + 筑基, 11 slots each)", len(s.EquipmentTemplates))
	}
	if len(s.ItemTemplates) == 0 {
		t.Error("no item templates in scope")
	}
	for _, id := range []string{"EQP_EQLQWPNQM_DEFAULT_ICON_V001", "EQP_EQZJRING_DEFAULT_ICON_V001", "EQP_SHOPHP01_DEFAULT_ICON_V001", "CHR_NPC_QH01_BUST_V001"} {
		if !slices.Contains(s.Resources, id) {
			t.Errorf("resources lack %s", id)
		}
	}
}
