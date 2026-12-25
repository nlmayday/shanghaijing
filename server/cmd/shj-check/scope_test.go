package main

import (
	"reflect"
	"strings"
	"testing"
)

// testGraph: platform <- rules <- world <- aoi <- cmd/tool; rules <- domain.
func testGraph() []pkgInfo {
	return []pkgInfo{
		{Dir: ".", Deps: nil},
		{Dir: "internal/platform", Deps: nil},
		{Dir: "internal/rules", Deps: []string{"internal/platform"}},
		{Dir: "internal/rules/attr", Deps: []string{"internal/rules"}},
		{Dir: "internal/world", Deps: []string{"internal/rules"}},
		{Dir: "internal/world/aoi", Deps: []string{"internal/world"}},
		{Dir: "internal/domain", Deps: []string{"internal/rules"}},
		{Dir: "cmd/tool", Deps: []string{"internal/world/aoi"}},
	}
}

func scopeOf(changed, incoming string) scopeResult {
	return computeScope(strings.Fields(changed), strings.Fields(incoming), testGraph(), []string{"internal/rules", "internal/world/aoi"})
}

func TestScopeGoPackagesIncludeDependents(t *testing.T) {
	r := scopeOf("server/internal/world/mover.go", "")
	want := []string{"./cmd/tool", "./internal/world", "./internal/world/aoi"}
	if !reflect.DeepEqual(r.GoPkgs, want) {
		t.Fatalf("GoPkgs = %v, want %v", r.GoPkgs, want)
	}
	if r.GoAll || r.Web || r.Full {
		t.Fatalf("unexpected flags: %+v", r)
	}
	if !reflect.DeepEqual(r.NoRace, []string{"./internal/world/aoi"}) {
		t.Fatalf("NoRace = %v", r.NoRace)
	}
}

func TestScopeTestdataBelongsToOwningPackage(t *testing.T) {
	r := scopeOf("server/internal/domain/testdata/x.yaml", "")
	if !reflect.DeepEqual(r.GoPkgs, []string{"./internal/domain"}) {
		t.Fatalf("GoPkgs = %v", r.GoPkgs)
	}
}

func TestScopeOnlyWebSkipsGo(t *testing.T) {
	r := scopeOf("web/src/ui/Button.tsx", "")
	if len(r.GoPkgs) != 0 || r.GoAll || !r.Web {
		t.Fatalf("web-only change: %+v", r)
	}
}

func TestScopeOnlyGoSkipsWeb(t *testing.T) {
	r := scopeOf("server/internal/domain/bag.go", "")
	if r.Web || len(r.GoPkgs) == 0 {
		t.Fatalf("go-only change: %+v", r)
	}
}

func TestScopeDocsOnlyIsEmpty(t *testing.T) {
	r := scopeOf("docs/tasks/P1/D.md AGENTS.md", "")
	if len(r.GoPkgs) != 0 || r.GoAll || r.Web || r.Full {
		t.Fatalf("docs-only change: %+v", r)
	}
}

func TestScopeDataAndProtoWiden(t *testing.T) {
	if r := scopeOf("data/config/skill/skills.yaml", ""); !r.GoAll || r.Web {
		t.Fatalf("data change: %+v", r)
	}
	if r := scopeOf("proto/shj/v1/world.proto", ""); !r.GoAll || !r.Web {
		t.Fatalf("proto change: %+v", r)
	}
	if r := scopeOf("server/go.mod", ""); !r.GoAll {
		t.Fatalf("go.mod change: %+v", r)
	}
}

// AGENTS.md §3 step 5 (DEC-2026-171, 总指挥 2026-12-15 细化): the branch's own
// change touching proto/, platform, rules, go.mod, Makefile or the web budget
// runs the full check. Commits that only arrived with a rebase do not: their
// authors checked them and make check-main covers main.
func TestScopeFullFromTriggers(t *testing.T) {
	for _, f := range []string{"proto/shj/v1/a.proto", "server/internal/platform/clock/c.go", "server/internal/rules/attr/a.go",
		"server/go.mod", "Makefile", "web/budget.config.json"} {
		if r := scopeOf("", f); r.Full {
			t.Errorf("incoming-only %s must not require the full check: %+v", f, r)
		}
		if r := scopeOf(f, ""); !r.Full {
			t.Errorf("own change to %s should require the full check", f)
		}
	}
	if r := scopeOf("server/internal/world/a.go web/src/a.ts", "server/internal/world/b.go docs/x.md"); r.Full {
		t.Errorf("changes outside the trigger paths must not trigger Full: %+v", r)
	}
}

// DEC-2026-153③: a change under data/ makes check-quick run data-check.
func TestScopeDataChangeRunsDataCheck(t *testing.T) {
	for _, f := range []string{"data/config/skill/skills.yaml", "data/schema/_common/fx_keys.yaml", "data/maps/w01/map.yaml"} {
		if r := scopeOf(f, ""); !r.DataCheck {
			t.Errorf("change %s should run data-check", f)
		}
	}
	for _, f := range []string{"server/internal/world/a.go", "web/src/a.ts", "docs/tasks/P1/D.md"} {
		if r := scopeOf(f, ""); r.DataCheck {
			t.Errorf("change %s should not run data-check", f)
		}
	}
	// Incoming commits alone never add the step: only the branch's own change set does.
	if r := scopeOf("", "data/config/skill/skills.yaml"); r.DataCheck {
		t.Errorf("incoming-only data change must not run data-check: %+v", r)
	}
}

func TestScopePrintsAssignments(t *testing.T) {
	var out strings.Builder
	printScope(&out, scopeResult{GoPkgs: []string{"./a", "./b"}, Web: true})
	want := "GO_ALL=0\nGO_PKGS=./a ./b\nGO_NORACE=\nWEB=1\nFULL=0\nDATA_CHECK=0\nSIM_FULL=0\n"
	if out.String() != want {
		t.Fatalf("printScope = %q, want %q", out.String(), want)
	}
}

// 总指挥 2026-12-15: a web-only branch rebased over commits that changed proto
// and Go runs the whole front-end check (ts, size; check-quick regenerates
// stale generated code first) but no Go: the incoming Go packages are not the
// branch's own change.
func TestScopeWebOnlyBranchOverIncomingProto(t *testing.T) {
	r := scopeOf("web/src/a.ts", "proto/shj/v1/a.proto server/internal/world/a.go server/internal/rules/attr/a.go")
	if r.Full || r.GoAll || len(r.GoPkgs) != 0 || !r.Web {
		t.Errorf("web-only branch over incoming proto/Go: %+v, want web only", r)
	}
}

// 总指挥 2026-12-25: check-quick runs Go tests with -short, which skips the
// long simulation cases of internal/sim. The full sim (no -short) runs in
// check-main and in check-quick when the branch's own change touches the sim
// package, rules, or the combat, loot and economy config the simulations read.
func TestScopeSimFullTriggers(t *testing.T) {
	for _, f := range []string{
		"server/internal/sim/ruler.go", "server/internal/sim/scenarios/a.yaml", "server/internal/rules/attr/a.go",
		"data/config/combat/combat_rules.yaml", "data/config/combat/builds/build_band.yaml", "data/config/skill/skills.yaml",
		"data/config/class/base_stats.yaml", "data/config/monster/monster_templates.yaml", "data/config/loot/loot_profiles.yaml",
		"data/config/item/equipment_templates.yaml", "data/config/affix/affixes.yaml", "data/config/set/sets.yaml",
		"data/config/soul/soul_species.yaml", "data/config/realm/realms.yaml", "data/config/eco/currencies.yaml",
		"data/config/prod/enhance_levels.yaml", "data/config/commerce/monthly_pass.yaml",
		"data/config/npc/shops.yaml", "data/config/npc/offers.yaml", "data/config/loot/params/p.yaml",
		"data/config/quest/reward_bundles.yaml", "data/config/activity/rewards.yaml", "data/config/achieve/rewards.yaml",
	} {
		if r := scopeOf(f, ""); !r.SimFull {
			t.Errorf("own change to %s should run the full sim", f)
		}
		if r := scopeOf("", f); r.SimFull {
			t.Errorf("incoming-only %s must not run the full sim: %+v", f, r)
		}
	}
	for _, f := range []string{
		"server/internal/world/a.go", "server/internal/simx/a.go", "web/src/a.ts", "docs/tasks/README.md",
		"data/config/npc/npcs.yaml", "data/config/npc/transport.yaml", "data/config/ux/hotbar.yaml",
		"data/maps/w01/map.yaml", "data/schema/_common/fx_keys.yaml",
	} {
		if r := scopeOf(f, ""); r.SimFull {
			t.Errorf("change %s should keep -short for the sim: %+v", f, r)
		}
	}
}

func TestScopePrintsSimFull(t *testing.T) {
	var out strings.Builder
	printScope(&out, scopeResult{SimFull: true})
	if !strings.Contains(out.String(), "\nSIM_FULL=1\n") {
		t.Fatalf("printScope = %q, want a SIM_FULL=1 line", out.String())
	}
}
