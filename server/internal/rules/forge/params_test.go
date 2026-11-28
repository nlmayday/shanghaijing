package forge

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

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

// loadParams builds forge Params from testdata; nodes, realm multipliers and
// slot weights come from the realm and item expectation files.
func loadParams(t *testing.T) Params {
	t.Helper()
	p := Params{FormulaVersion: "FORGE-TEST"}
	for _, r := range readRows(t, "../realm/testdata/realm_nodes.txt") {
		p.Nodes = append(p.Nodes, NodeRow{Node: build.Node(atoi(t, r[0])), Realm: build.RealmID(r[1]), Attack: atoi(t, r[4])})
	}
	materials := map[string][]string{}
	for _, r := range readRows(t, "testdata/forge.txt") {
		switch r[0] {
		case "gold_per_material":
			p.GoldPerMaterial = atoi(t, r[1])
		case "node_ref_attack":
			p.NodeRefAttack = atoi(t, r[1])
		case "min_material_per_level":
			p.MinMaterialPerLevel = atoi(t, r[1])
		case "level":
			p.Levels = append(p.Levels, LevelRow{Level: int(atoi(t, r[1])), Bonus: num.BPS(atoi(t, r[2])), SetBaseCost: atoi(t, r[3])})
		case "material":
			materials[r[1]] = r[2:]
		default:
			loadExtra(t, &p, r)
		}
	}
	for _, r := range readRows(t, "../realm/testdata/realms.txt") {
		m := materials[r[0]]
		p.Realms = append(p.Realms, RealmRow{Realm: build.RealmID(r[0]), Order: int(atoi(t, r[1])),
			Radicand: num.RealmRadicand(atoi(t, r[2])), Material: build.MaterialID(m[0]), Equivalent: atoi(t, m[1])})
	}
	for _, r := range readRows(t, "../item/testdata/slots.txt") {
		p.Slots = append(p.Slots, SlotWeight{Slot: build.SlotID(r[0]), Weight: num.BPS(atoi(t, r[1]))})
	}
	return p
}
