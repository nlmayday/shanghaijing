package num

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

// testdata/material_costs.txt holds every node × slot × level (enhancement)
// and node × slot (craft, reforge) and node × slot × quality (salvage) case of
// the sqrt material formulas in 02_requirements/22 §2, §5, §6, §7.
//
// How it was produced: a one-off script (kept outside the repo) imported
// tools/equipment_growth_validator.py, reused its inputs (node attack parsed
// from the 02_requirements/06 growth table, slot weights per 07 §2, enhancement
// bases per 22 §2, quality Q per 07 §4) and its Decimal expressions, and wrote
// the raw ceil/floor value before the formula's max(1, ·). It also asserted
// that max(1, raw) equals the validator's own enhance_level_cost. The Go side
// must reproduce each value exactly with integer arithmetic.

type materialCase struct {
	line             string
	cNum, cDen, p, q int64
	mode             Rounding
	want             int64
}

func loadMaterialCases(t *testing.T) []materialCase {
	t.Helper()
	f, err := os.Open("testdata/material_costs.txt")
	if err != nil {
		t.Fatalf("open cross-check data: %v", err)
	}
	defer func() { _ = f.Close() }()
	var out []materialCase
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, parseMaterialCase(t, line))
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan cross-check data: %v", err)
	}
	return out
}

func parseMaterialCase(t *testing.T, line string) materialCase {
	t.Helper()
	fs := strings.Fields(line)
	if len(fs) != 11 {
		t.Fatalf("bad cross-check line %q", line)
	}
	ints := make([]int64, 0, 5)
	for _, idx := range []int{5, 6, 7, 8, 10} {
		v, err := strconv.ParseInt(fs[idx], 10, 64)
		if err != nil {
			t.Fatalf("line %q field %d: %v", line, idx, err)
		}
		ints = append(ints, v)
	}
	mode, err := ParseRounding(fs[9])
	if err != nil {
		t.Fatalf("line %q: %v", line, err)
	}
	return materialCase{line: line, cNum: ints[0], cDen: ints[1], p: ints[2], q: ints[3], mode: mode, want: ints[4]}
}

func TestMaterialFormulasMatchDecimalValidator(t *testing.T) {
	cases := loadMaterialCases(t)
	if len(cases) < 200 {
		t.Fatalf("cross-check has %d cases; P0-S03 requires at least 200", len(cases))
	}
	nodes, formulas := map[int64]bool{}, map[string]bool{}
	for _, c := range cases {
		fs := strings.Fields(c.line)
		formulas[fs[0]] = true
		nodes[c.p] = true
		got, err := MulSqrtRatio(c.cNum, c.cDen, c.p, c.q, c.mode)
		if err != nil || got != c.want {
			t.Errorf("%s: got %d, %v; want %d", c.line, got, err, c.want)
		}
	}
	if len(nodes) != 20 || len(formulas) != 4 {
		t.Errorf("coverage: %d nodes, %d formulas; want 20 and 4", len(nodes), len(formulas))
	}
}

// 02_requirements/22 §2.1: node-20 whole-set +0→+12 material total is 1147
// after per-slot, per-level ceil and the formula's max(1, ·).
func TestEnhancementNode20Total(t *testing.T) {
	var total int64
	for _, c := range loadMaterialCases(t) {
		fs := strings.Fields(c.line)
		if fs[0] != "enhance" || fs[1] != "20" {
			continue
		}
		got, err := MulSqrtRatio(c.cNum, c.cDen, c.p, c.q, c.mode)
		if err != nil {
			t.Fatalf("%s: %v", c.line, err)
		}
		total += max(1, got)
	}
	if total != 1147 {
		t.Errorf("node 20 enhancement total = %d; want 1147", total)
	}
}
