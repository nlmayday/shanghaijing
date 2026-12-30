package check

import (
	"strings"
	"testing"
)

// P2-D06 (ISS-398⑥, 总指挥 2026-12-30): CFG-X-STAGE-SCOPE checks the service
// NPC roster by content, not only by presence: every listed NPC offers exactly
// the service types 02_requirements/24§4 names for it (planned_npc_services in
// the stage scope list), the types this stage has not built are open: false,
// and 24§4 services that have no service type yet keep the NPC's warning.

func serviceRosterFixture(t *testing.T) (*fixture, Scope) {
	f, s := scopeFixture(t)
	f.use("npc/npcs", "npc/shops")
	svcBase := f.row("npc/shops", 0)
	svc := func(id, kind string, open any) map[string]any {
		r := cloneRow(svcBase, map[string]any{"id": id, "service_id": id, "type": kind})
		if kind != "SHOP" {
			delete(r, "purchase_undo_window_ms_ref")
			delete(r, "tier_source")
		}
		delete(r, "route_ids")
		if open != nil {
			r["open"] = open
		}
		return r
	}
	f.setRows("npc/shops", []map[string]any{
		svc("svc_q", "QUEST", nil), svc("svc_shop", "SHOP", nil),
		svc("svc_forge", "FORGE", false), svc("svc_forge_open", "FORGE", nil),
	})
	base := f.row("npc/npcs", 0)
	mk := func(id string, svcs ...any) map[string]any {
		return cloneRow(base, map[string]any{"id": id, "npc_id": id, "map_id": "m_plan", "service_ids": svcs})
	}
	f.setRows("npc/npcs", []map[string]any{
		mk("n_ok", "svc_q", "svc_shop"),
		mk("n_wrong", "svc_q"),
		mk("n_pending"),
		mk("n_forge", "svc_forge"),
	})
	h := strings.Repeat("a", 64)
	s.Maps = []ScopeMap{{ID: "m_plan", NavmeshVersion: 1, BakeContentHash: h}}
	s.PlannedServiceNPCs = []string{"n_ok", "n_wrong", "n_pending", "n_forge"}
	s.PlannedNPCServices = map[string]PlannedServices{
		"n_ok":      {Types: []string{"SHOP", "QUEST"}, Pending: []string{"帮助"}},
		"n_wrong":   {Types: []string{"QUEST", "TRANSPORT"}},
		"n_pending": {Pending: []string{"图鉴", "历史回看"}},
		"n_forge":   {Types: []string{"FORGE"}},
	}
	s.ClosedServiceTypes = []string{"FORGE", "MARKET", "SOUL_REPAIR"}
	return f, s
}

func TestP2D06RosterServiceTypesMatch24(t *testing.T) {
	f, s := serviceRosterFixture(t)
	fs := runScope(f, &s, ExtraStageScope)
	mustFail(t, fs, ExtraStageScope, "n_wrong", "TRANSPORT")
	mustWarn(t, fs, ExtraStageScope, "planned_service_npcs", "n_pending", "待建", "图鉴")
	for _, fd := range fs {
		if fd.Check == ExtraStageScope && (strings.Contains(fd.String(), "n_ok") || strings.Contains(fd.String(), "n_forge")) {
			t.Fatalf("an NPC whose types match 24§4 must not be reported: %s", fd)
		}
	}
	// The 24§4 services without a service type of an NPC that serves are noted.
	c, _ := Default().Get(ExtraStageScope)
	ctx := f.context()
	ctx.Scope = &s
	if notes := strings.Join(c.Scoped(ctx), "\n"); !strings.Contains(notes, "n_ok") || !strings.Contains(notes, "帮助") {
		t.Fatalf("notes must name n_ok's pending 帮助: %q", notes)
	}
}

func TestP2D06ClosedServiceTypesNotOpen(t *testing.T) {
	f, s := serviceRosterFixture(t)
	nps := f.rows("npc/npcs")
	nps[3]["service_ids"] = []any{"svc_forge_open"}
	mustFail(t, runScope(f, &s, ExtraStageScope), ExtraStageScope, "svc_forge_open", "open")
}

func TestP2D06RosterListsAgree(t *testing.T) {
	f, s := serviceRosterFixture(t)
	s.PlannedServiceNPCs = append(s.PlannedServiceNPCs, "n_unplanned")
	mustFail(t, runScope(f, &s, ExtraStageScope), ExtraStageScope, "planned_npc_services", "n_unplanned")
}

// CFG-CHK-010 (P2-D06 item 7): the 35 of check_targets is the whole game's
// service NPC count (五区 23 + 山海城 12, 06_data/04§9.3); with a stage roster
// the check no longer counts every npc/npcs row against it (34 rows included
// quest NPCs and the preview map) but reports the rest as 尚无数据.
func TestP2D06Chk010FollowsStageRoster(t *testing.T) {
	f, s := serviceRosterFixture(t)
	for _, fd := range runScope(f, &s, "CFG-CHK-010") {
		if strings.Contains(fd.String(), "service_npcs") {
			t.Fatalf("with a stage roster CFG-CHK-010 must not compare the row count: %s", fd)
		}
	}
	c, _ := Default().Get("CFG-CHK-010")
	if c.Scoped == nil {
		t.Fatal("CFG-CHK-010 has no 尚无数据 notes")
	}
	ctx := f.context()
	ctx.Scope = &s
	notes := strings.Join(c.Scoped(ctx), "\n")
	if !strings.Contains(notes, "35") || !strings.Contains(notes, "4") || !strings.Contains(notes, "尚无数据") {
		t.Fatalf("notes must name the roster 4 and the full 35 as 尚无数据: %q", notes)
	}
	// Without a stage scope the full count is still compared.
	mustWarnOrFail(t, f.run("CFG-CHK-010"), "CFG-CHK-010", "service_npcs")
}

func mustWarnOrFail(t *testing.T, fs []Finding, id string, want string) {
	t.Helper()
	for _, f := range fs {
		if f.Check == id && strings.Contains(f.String(), want) {
			return
		}
	}
	t.Fatalf("no %s finding containing %q in:\n%s", id, want, findingsText(fs))
}

// CFG-CHK-007, shop and buyback part (24§7, §7.2, §8.2; 06_data/04§9.3): a
// shop's buying price must be above what the same goods sell back to an NPC
// for and above their buyback price. Goods bought bound sell back for 0 and
// never enter the buyback list; a shop may not sell unbound goods an NPC buys
// (there is no NPC price to compare with).
func shopArbFixture(t *testing.T) *fixture {
	return newFixture(t).use("npc/offers", "npc/shops", "npc/npcs", "item/item_templates")
}

func TestP2D06ShopArbitragePasses(t *testing.T) {
	mustPass(t, shopArbFixture(t).run("CFG-CHK-007"))
}

func TestP2D06ShopArbitrageRejected(t *testing.T) {
	cases := map[string]struct {
		edit func(*fixture)
		want []string
	}{
		"free goods": {func(f *fixture) { f.row("npc/offers", 0)["base_price"] = int64(0) }, []string{"offer_potion_hp_1", "price"}},
		"bound goods in the buyback list": {func(f *fixture) { f.row("npc/offers", 1)["buyback_eligible"] = true },
			[]string{"offer_refine_lq", "buyback"}},
		"unbound goods an NPC buys": {func(f *fixture) {
			f.row("npc/offers", 1)["binding"] = "UNBOUND"
			f.row("item/item_templates", 2)["sellable_to_npc"] = true
		}, []string{"offer_refine_lq", "item_qingshi_sand", "sell"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := shopArbFixture(t)
			c.edit(f)
			mustFail(t, f.run("CFG-CHK-007"), "CFG-CHK-007", c.want...)
		})
	}
}
