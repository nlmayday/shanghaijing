package affix_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
)

// formalSet reads data/config/monster/variant_affixes.yaml (P2-D04).
func formalSet(t testing.TB) *affix.Set {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "config", "monster", "variant_affixes.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	for _, r := range doc.(map[string]any)["rows"].([]any) {
		rows = append(rows, r.(map[string]any))
	}
	s, err := affix.SetFrom(rows)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ids(as []*affix.Affix) []string {
	out := make([]string, 0, len(as))
	for _, a := range as {
		out = append(out, a.ID)
	}
	return out
}

// 10 §6: a node-1 rare never draws 吸灵 (newbie_node_1); a node-2 rare's
// pool holds all six but echo is banned for normal ranged monsters.
func TestLegalPoolHonoursBannedTargets(t *testing.T) {
	s := formalSet(t)
	node1 := ids(s.Legal(affix.Subject{Rank: "RARE", Node: 1}, nil))
	if slices.Contains(node1, "siphon") || len(node1) != 5 {
		t.Errorf("node-1 rare pool %v, want five affixes without siphon", node1)
	}
	if all := ids(s.Legal(affix.Subject{Rank: "RARE", Node: 2}, nil)); len(all) != 6 {
		t.Errorf("node-2 rare pool %v, want all six", all)
	}
	if r := ids(s.Legal(affix.Subject{Rank: "NORMAL_RANGED", Node: 2}, nil)); slices.Contains(r, "echo") {
		t.Errorf("normal ranged pool %v holds echo", r)
	}
	if r := ids(s.Legal(affix.Subject{Rank: "TEAM_BOSS", Node: 2, SoloBoss: true, ShieldPhase: true}, nil)); slices.Contains(r, "swift") ||
		slices.Contains(r, "symbiosis") || slices.Contains(r, "hard_shell") {
		t.Errorf("solo team boss with a shield phase pool %v", r)
	}
	if r := ids(s.Legal(affix.Subject{Rank: "RARE", Node: 2, NearCaveExtraction: true}, nil)); slices.Contains(r, "rift") {
		t.Errorf("near a cave extraction pool %v holds rift", r)
	}
}

// One affix is drawn from the legal pool, uniformly; a node-1 rare never
// draws siphon over many draws, and every legal affix comes up.
func TestDrawFromLegalPool(t *testing.T) {
	s := formalSet(t)
	seen := map[string]int{}
	var scratch []*affix.Affix
	for i := range uint64(3000) {
		a, sc, ok := s.Draw(affix.Subject{Rank: "RARE", Node: 1}, rng.NewGen(i+1, 0), scratch)
		scratch = sc
		if !ok {
			t.Fatal("empty pool")
		}
		seen[a.ID]++
	}
	if seen["siphon"] != 0 || len(seen) != 5 {
		t.Fatalf("draws %v", seen)
	}
	for id, n := range seen {
		if n < 450 || n > 750 { // 600 expected each
			t.Errorf("%s drawn %d of 3000", id, n)
		}
	}
}

// 10 §6 last paragraph: affixes add no loot rolls; the table refuses a row
// that would.
func TestAffixesAddNoLootRolls(t *testing.T) {
	row := map[string]any{"affix_id": "x", "extra_loot_rolls": int64(1),
		"modifiers": []any{map[string]any{"kind": "STAT_RATIO", "stat_id": "DEF", "value_bps": int64(100)}}}
	if _, err := affix.SetFrom([]map[string]any{row}); err == nil {
		t.Fatal("a row with extra loot rolls was accepted")
	}
}

// The formal modifiers read as configured (10 §6).
func TestFormalModifiers(t *testing.T) {
	s := formalSet(t)
	get := func(id string, k affix.Kind) affix.Modifier {
		a, ok := s.Get(id)
		if !ok {
			t.Fatalf("no affix %s", id)
		}
		m, ok := a.Mod(k)
		if !ok {
			t.Fatalf("%s has no %s", id, k)
		}
		return m
	}
	if m := get("echo", affix.NthBasicHit); m.EveryN != 3 || m.Coef != 5000 || m.Radius != 2000 || m.MaxTargets != 8 || m.Delay != 600 {
		t.Errorf("echo %+v", m)
	}
	if m := get("rift", affix.OnDeathArea); m.Coef != 10000 || m.Radius != 2000 || m.Delay != 1000 {
		t.Errorf("rift %+v", m)
	}
	if m := get("siphon", affix.OnHitStatus); m.Effect == "" || m.ValueBPS != 1000 || m.Stat != attr.StatAntiHeal || m.Duration != 3000 || m.Stackable {
		t.Errorf("siphon %+v", m)
	}
	if m := get("symbiosis", affix.SameAffixAura); m.Radius != 10_000 || m.PerUnitBPS != 1000 || m.CapBPS != 2000 {
		t.Errorf("symbiosis %+v", m)
	}
}

// Way 1 (attribute sources): STAT_RATIO rows are combat-layer ratio sources
// of the affix provider; the aura adds its current bonus as a fixed source.
func TestProviderSources(t *testing.T) {
	s := formalSet(t)
	swift, _ := s.Get("swift")
	src, err := affix.Provider{A: swift}.AppendSources(nil)
	if err != nil || len(src) != 1 || src[0].Stat != attr.StatMoveSpeed || src[0].Kind != attr.KindRatio ||
		src[0].Layer != attr.LayerCombat || src[0].Raw != 1500 {
		t.Fatalf("swift sources %+v %v", src, err)
	}
	sym, _ := s.Get("symbiosis")
	src, _ = affix.Provider{A: sym}.AppendSources(nil)
	if len(src) != 0 {
		t.Fatalf("symbiosis alone %+v", src)
	}
	src, _ = affix.Provider{A: sym, Aura: 2000}.AppendSources(nil)
	if len(src) != 1 || src[0].Stat != attr.StatDamageReduction || src[0].Kind != attr.KindFixed || src[0].Raw != 2000 {
		t.Fatalf("symbiosis aura %+v", src)
	}
}
