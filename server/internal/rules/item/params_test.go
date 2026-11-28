package item

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func readRows(t *testing.T, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	var rows [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rows = append(rows, strings.Fields(line))
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	return rows
}

func atoi(t *testing.T, s string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func rounding(t *testing.T, s string) num.Rounding {
	t.Helper()
	m, err := num.ParseRounding(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// loadParams builds item Params from testdata. Node anchors come from the
// realm package's expectation file (same source table, 02_requirements/06 §3).
func loadParams(t *testing.T) Params {
	t.Helper()
	p := Params{FormulaVersion: "ITEM-TEST"}
	for _, r := range readRows(t, "../realm/testdata/realm_nodes.txt") {
		p.Anchors = append(p.Anchors, attr.NodeAnchors{Node: build.Node(atoi(t, r[0])), Realm: build.RealmID(r[1]),
			Attack: atoi(t, r[4]), HP: atoi(t, r[5]), Defense: atoi(t, r[6]), K: atoi(t, r[7])})
	}
	for _, r := range readRows(t, "testdata/slots.txt") {
		p.Slots = append(p.Slots, SlotRow{Slot: build.SlotID(r[0]), Weight: num.BPS(atoi(t, r[1])), ClassWeapon: r[2] == "1",
			BaseEPU: AxisValues{Attack: atoi(t, r[3]), HP: atoi(t, r[4]), Defense: atoi(t, r[5])}})
	}
	for _, r := range readRows(t, "testdata/templates.txt") {
		row := TemplateRow{Template: build.TemplateID(r[0]), Slot: build.SlotID(r[1]), Realm: build.RealmID(r[2])}
		if r[3] != "-" {
			row.Classes = []build.ClassID{build.ClassID(r[3])}
		}
		p.Templates = append(p.Templates, row)
	}
	for _, r := range readRows(t, "testdata/base_stats.txt") {
		p.BaseStats = append(p.BaseStats, BaseStatRow{Node: build.Node(atoi(t, r[0])), Slot: build.SlotID(r[1]),
			Stats: AxisValues{Attack: atoi(t, r[2]), HP: atoi(t, r[3]), Defense: atoi(t, r[4])}})
	}
	for _, r := range readRows(t, "testdata/item.txt") {
		switch r[0] {
		case "quality":
			p.Qualities = append(p.Qualities, QualityRow{Grade: build.Grade(r[1]), Order: int(atoi(t, r[2])), Multiplier: num.RatioFP(atoi(t, r[3]))})
		case "levels_per_node":
			p.LevelsPerNode = int(atoi(t, r[1]))
		case "natural_total_epu":
			p.NaturalTotal = atoi(t, r[1])
		case "axis_share_attack_bps":
			p.AxisShare.Attack = num.BPS(atoi(t, r[1]))
		case "axis_share_hp_bps":
			p.AxisShare.HP = num.BPS(atoi(t, r[1]))
		case "axis_share_defense_bps":
			p.AxisShare.Defense = num.BPS(atoi(t, r[1]))
		case "base_rounding":
			p.BaseRounding = rounding(t, r[1])
		default:
			t.Fatalf("item.txt: unknown key %s", r[0])
		}
	}
	return p
}

func cloneParams(p Params) Params {
	p.Anchors = append([]attr.NodeAnchors(nil), p.Anchors...)
	p.Slots = append([]SlotRow(nil), p.Slots...)
	p.Templates = append([]TemplateRow(nil), p.Templates...)
	p.BaseStats = append([]BaseStatRow(nil), p.BaseStats...)
	p.Qualities = append([]QualityRow(nil), p.Qualities...)
	return p
}
