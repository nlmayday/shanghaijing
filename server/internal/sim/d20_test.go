package sim

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// P1-D20 测试先行 1: the G2 cycle and the g2-four-set review are
// reproducible at a fixed seed (shj-sim writes the config hash and seed
// into every report header, cmd/shj-sim main).
func TestD20GraduationReproducible(t *testing.T) {
	skipLongInShort(t)
	in := gradInput(t, unifyChars)
	targets, err := in.Targets()
	if err != nil {
		t.Fatal(err)
	}
	var g2 []GradTarget
	for _, tg := range targets {
		if strings.HasPrefix(tg.name(), "G2") {
			g2 = append(g2, tg)
		}
	}
	if len(g2) != 1 {
		t.Fatalf("G2 targets %d, want 1", len(g2))
	}
	a, err := GraduationCycles(in, BaseGradScenario(), g2)
	if err != nil {
		t.Fatal(err)
	}
	b, err := GraduationCycles(in, BaseGradScenario(), g2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("G2 cycles differ between two runs with the same seed")
	}
	ra, err := GraduationReviews(in)
	if err != nil {
		t.Fatal(err)
	}
	rb, err := GraduationReviews(in)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ra, rb) || len(ra) == 0 || ra[0].ID != "g2-four-set" {
		t.Errorf("g2-four-set review not reproducible: %+v", ra)
	}
}

// P1-D20 约束检查, 23 §10: no hidden pity and no personal dynamic odds. The
// equipment grade pool of every elite-or-better tier is the published
// config row whatever the character's luck or event history.
func TestD20NoPityOrPersonalOdds(t *testing.T) {
	p := lootBundle(t).Loot.Params
	rows := map[loot.Tier][]uint64{}
	for _, tier := range []loot.Tier{"ELITE", "REGION_BOSS", "RAID_BOSS"} {
		ev := loot.DeathEvent{EventID: 1, MonsterID: "m", Tier: tier, Node: build.Node(10), Region: "QINGQIU", Eligible: 1}
		base, err := loot.GradePool(p, ev)
		if err != nil {
			t.Fatalf("%s: %v", tier, err)
		}
		rows[tier] = base.Weights
		for _, v := range []struct {
			luck  int64
			event uint64
		}{{40, 1}, {0, 999_999}, {40, 123_456_789}} {
			ev.Luck, ev.EventID = v.luck, v.event
			got, err := loot.GradePool(p, ev)
			if err != nil || !slices.Equal(got.Weights, base.Weights) {
				t.Errorf("%s luck %d event %d: weights %v, want %v (%v)", tier, v.luck, v.event, got.Weights, base.Weights, err)
			}
		}
	}
	// DEC-2026-112①: field elite 0/50/50/0/0, region boss 0/10/85/5/0.
	if !slices.Equal(rows["ELITE"], []uint64{0, 5000, 5000, 0, 0}) || !slices.Equal(rows["REGION_BOSS"], []uint64{0, 1000, 8500, 500, 0}) {
		t.Errorf("elite %v region boss %v, want DEC-2026-112 weights", rows["ELITE"], rows["REGION_BOSS"])
	}
}

// P1-D20 约束检查, 23 §10 and 08: xian and shen souls are reachable only
// through the cave scene pools, never from a monster route.
func TestD20TopSoulsScenePoolOnly(t *testing.T) {
	s, err := reachSection(lootBundle(t).Loot.Params)
	if err != nil {
		t.Fatal(err)
	}
	only := cell(t, s, "soul_grade", "scene_pool_only")
	for _, g := range []string{"xian", "shen"} {
		if !strings.Contains(only, g) {
			t.Errorf("soul grade %s reachable outside the scene pools: scene_pool_only %s", g, only)
		}
	}
}

// P1-D20 约束检查 (P0-G02 regression): 150 kills stay within 600r and no
// reward-ledger account is over its cap in any of the five realms.
func TestD20StoneAndLedgerWithinCaps(t *testing.T) {
	b := lootBundle(t)
	sec, err := Hand150(b.Loot.Params, b.Econ.Params)
	if err != nil {
		t.Fatal(err)
	}
	if len(sec.Rows) != 5 {
		t.Fatalf("150-kill rows %d, want 5 realms", len(sec.Rows))
	}
	for _, r := range sec.Rows {
		if cell(t, sec, r[0], "within_600r") != "true" {
			t.Errorf("150 kills above 600r: %v", r)
		}
	}
	rep, err := Ledger(ledgerInput(t))
	if err != nil {
		t.Fatal(err)
	}
	totals := sectionByTitle(t, rep, "任务预算实际占用合计")
	if len(totals.Rows) != 5 {
		t.Fatalf("ledger rows %d, want 5 realms", len(totals.Rows))
	}
	for _, r := range totals.Rows {
		if cell(t, totals, r[0], "over") != "0" {
			t.Errorf("ledger %s over its caps: %v", r[0], r)
		}
	}
}

// P1-D20 约束检查, 00 §9 item 4 (DEC-2026-102 denominator): the
// enhancement share of all seven bands stays within its red line.
func TestD20EnhanceShareWithin(t *testing.T) {
	in := gradInput(t, unifyChars)
	targets, err := in.Targets()
	if err != nil {
		t.Fatal(err)
	}
	res, err := GraduationCycles(in, BaseGradScenario(), targets)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 7 {
		t.Fatalf("%d bands, want 7", len(res))
	}
	for _, c := range res {
		if !c.ShareSimWithin {
			t.Errorf("%s: enhancement share %.4f outside %.2f–%.2f", c.Target.name(), c.ShareSim, c.ShareMin, c.ShareMax)
		}
	}
}
