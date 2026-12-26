package main

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The offline mode drives the game server's planner (world/lootbind.go
// lootPlanner: default strategies plus CONTRIBUTION) without a database.

// Normal, rare, elite and region boss strata exist, each on a configured
// monster of its tier with its loot profile's ownership rule.
func TestOfflineStrataCoverFourTiers(t *testing.T) {
	env := repoEnv(t)
	var tiers []string
	for _, s := range OfflineStrata(env) {
		tiers = append(tiers, string(s.Tier))
		if s.Monster == "" || s.MapID == "" || s.Profile == "" {
			t.Fatalf("stratum %+v", s)
		}
	}
	if !slices.Equal(tiers, []string{"NORMAL", "RARE", "ELITE", "REGION_BOSS"}) {
		t.Fatalf("tiers %v", tiers)
	}
}

// The boss engagement has two qualified players (about 3:1) and a last
// hitter below the threshold; only the two are eligible.
func TestOfflineBossEngagement(t *testing.T) {
	env := repoEnv(t)
	d, err := PlanDeath(env, stratumOf(t, env, "REGION_BOSS"), 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Eligible, []int64{FighterA, FighterB}) || slices.Contains(d.Eligible, LastHitter) {
		t.Fatalf("eligible %v", d.Eligible)
	}
	if d.Weights[FighterA] <= 2*d.Weights[FighterB] || d.Weights[FighterB] == 0 {
		t.Fatalf("weights %v", d.Weights)
	}
	if !d.PoolChecked || d.PoolMismatch {
		t.Fatalf("pool check %v/%v", d.PoolChecked, d.PoolMismatch)
	}
}

// A small offline run over all four tiers: no cell inconsistent, every
// exact check holds (roll counts, recipients, pool not multiplied).
func TestOfflineSmallRunConsistent(t *testing.T) {
	env := repoEnv(t)
	tl, info, err := Offline(env, OfflineInput{Seed: 1, Deaths: smallRun(), TailCap: smallRun()})
	if err != nil {
		t.Fatal(err)
	}
	r := Judge(env, tl)
	if r.Inconsistent != 0 || len(r.Errors) != 0 {
		for _, c := range r.Cells {
			if c.Verdict == CellInconsistent {
				t.Errorf("%s %s: %+v", c.Monster, c.Metric, c)
			}
		}
		t.Fatalf("%d inconsistent, errors %v", r.Inconsistent, r.Errors)
	}
	if len(info.Strata) != 4 || info.Strata[3].Deaths != smallRun() {
		t.Fatalf("info %+v", info)
	}
	for _, m := range []string{"recipient.ineligible", "pool.not_multiplied", "recipient.top_share"} {
		boss := stratumOf(t, env, "REGION_BOSS").Monster
		if c := cellOf(t, r, boss, m); c.Verdict == CellInconsistent || c.N == 0 {
			t.Fatalf("%s %+v", m, c)
		}
	}
	var md bytes.Buffer
	WriteReport(&md, ReportInput{Mode: "offline", Env: env, Result: r, Offline: &info})
	if !strings.Contains(md.String(), "## 结论") || !strings.Contains(md.String(), "recipient.top_share") {
		t.Fatalf("report:\n%s", md.String())
	}
}

// Two runs with the same seed give the same tally, whatever the scheduling.
func TestOfflineDeterministic(t *testing.T) {
	env := repoEnv(t)
	in := OfflineInput{Seed: 3, Deaths: 3_000, TailCap: 3_000}
	a, _, err := Offline(env, in)
	if err != nil {
		t.Fatal(err)
	}
	in.Workers = 1
	b, _, err := Offline(env, in)
	if err != nil {
		t.Fatal(err)
	}
	ra, rb := Judge(env, a), Judge(env, b)
	for i := range ra.Cells {
		if ra.Cells[i] != rb.Cells[i] {
			t.Fatalf("cell %d differs: %+v vs %+v", i, ra.Cells[i], rb.Cells[i])
		}
	}
}

// The offline planner is assembled as the game server assembles it: the
// body of world/lootbind.go lootPlanner must stay the expression this tool
// uses (gameServerPlanner). If the A line changes the game server's
// strategies, this test fails and the tool must follow.
func TestPlannerMatchesGameServer(t *testing.T) {
	want := bodyOf(t, filepath.Join("..", "..", "internal", "world", "lootbind.go"), "lootPlanner")
	got := bodyOf(t, "offline_plan.go", "gameServerPlanner")
	if got != want {
		t.Fatalf("lootPlanner is\n%s\nthis tool uses\n%s", want, got)
	}
}

func bodyOf(t *testing.T, path, fn string) string {
	t.Helper()
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != fn {
			continue
		}
		var b bytes.Buffer
		if err := format.Node(&b, fs, fd.Body); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	t.Fatalf("%s: no func %s", path, fn)
	return ""
}

// A stratum's monster dies at the node the world spawns it at: its first
// spawn group's spawn_node, else node_lo (bind.SpawnNodesOf, as world/spawn
// resolves it), so the offline tally matches world kills.
func TestOfflineStrataUseSpawnNode(t *testing.T) {
	env := repoEnv(t)
	normal := stratumOf(t, env, "NORMAL")
	if _, ok := env.SpawnNodes[normal.Monster]; !ok {
		t.Fatalf("no spawn node for %s: %v", normal.Monster, env.SpawnNodes)
	}
	moved := env
	moved.SpawnNodes = maps.Clone(env.SpawnNodes)
	moved.SpawnNodes[normal.Monster] = 3
	if s := stratumOf(t, moved, "NORMAL"); s.Node != 3 {
		t.Fatalf("spawn node 3: stratum %+v", s)
	}
}
