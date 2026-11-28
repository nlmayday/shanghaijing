// Package forgetest loads the forge package's testdata into forge.Params
// for tests of other B-line packages (econ, econ/arb). Test support only:
// production code never imports it. It mirrors forge's internal loader.
package forgetest

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Load returns forge.Params built from rulesDir/forge/testdata and the
// realm and item expectation files (rulesDir is server/internal/rules).
func Load(t testing.TB, rulesDir string) forge.Params {
	t.Helper()
	return loadParams(t, rulesDir)
}

func readRows(t testing.TB, path string) [][]string {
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

func atoi(t testing.TB, s string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

// loadParams builds forge forge.Params from testdata; nodes, realm multipliers and
// slot weights come from the realm and item expectation files.
func loadParams(t testing.TB, rulesDir string) forge.Params {
	t.Helper()
	p := forge.Params{FormulaVersion: "FORGE-TEST"}
	for _, r := range readRows(t, rulesDir+"/realm/testdata/realm_nodes.txt") {
		p.Nodes = append(p.Nodes, forge.NodeRow{Node: build.Node(atoi(t, r[0])), Realm: build.RealmID(r[1]), Attack: atoi(t, r[4])})
	}
	materials := map[string][]string{}
	for _, r := range readRows(t, rulesDir+"/forge/testdata/forge.txt") {
		switch r[0] {
		case "gold_per_material":
			p.GoldPerMaterial = atoi(t, r[1])
		case "node_ref_attack":
			p.NodeRefAttack = atoi(t, r[1])
		case "min_material_per_level":
			p.MinMaterialPerLevel = atoi(t, r[1])
		case "level":
			p.Levels = append(p.Levels, forge.LevelRow{Level: int(atoi(t, r[1])), Bonus: num.BPS(atoi(t, r[2])), SetBaseCost: atoi(t, r[3])})
		case "material":
			materials[r[1]] = r[2:]
		default:
			loadExtra(t, &p, r)
		}
	}
	for _, r := range readRows(t, rulesDir+"/realm/testdata/realms.txt") {
		m := materials[r[0]]
		p.Realms = append(p.Realms, forge.RealmRow{Realm: build.RealmID(r[0]), Order: int(atoi(t, r[1])),
			Radicand: num.RealmRadicand(atoi(t, r[2])), Material: build.MaterialID(m[0]), Equivalent: atoi(t, m[1])})
	}
	for _, r := range readRows(t, rulesDir+"/item/testdata/slots.txt") {
		p.Slots = append(p.Slots, forge.SlotWeight{Slot: build.SlotID(r[0]), Weight: num.BPS(atoi(t, r[1]))})
	}
	return p
}

// loadExtra handles forge.txt keys of later tasks.
func loadExtra(t testing.TB, p *forge.Params, r []string) {
	t.Helper()
	switch r[0] {
	case "inherit_retention":
		for _, f := range r[1:] {
			p.Inherit.Retention = append(p.Inherit.Retention, num.BPS(atoi(t, f)))
		}
	case "inherit_op_base":
		p.Inherit.OpBase = atoi(t, r[1])
	case "inherit_op_ref_attack":
		p.Inherit.OpRefAttack = atoi(t, r[1])
	case "inherit_op_gold":
		p.Inherit.OpGold = atoi(t, r[1])
	case "inherit_op_min":
		p.Inherit.OpMin = atoi(t, r[1])
	default:
		loadCraft(t, p, r)
	}
}

// loadCraft handles forge.txt keys of P0-B09.
func loadCraft(t testing.TB, p *forge.Params, r []string) {
	t.Helper()
	c := &p.Craft
	ints := map[string]*int64{"craft_q_ref_attack": &c.QRefAttack, "craft_base": &c.CraftBase, "craft_gold": &c.CraftGold,
		"reforge_base": &c.ReforgeBase, "reforge_gold": &c.ReforgeGold, "salvage_base": &c.SalvageBase,
		"craft_min_material": &c.MinMaterial, "upgrade_inputs": &c.UpgradeInputs, "upgrade_gold": &c.UpgradeGold}
	if dst, ok := ints[r[0]]; ok {
		*dst = atoi(t, r[1])
		return
	}
	switch r[0] {
	case "reforge_max":
		c.ReforgeMax = int(atoi(t, r[1]))
	case "craft_aptitude_scheme":
		c.AptitudeScheme = item.AptitudeScheme(r[1])
	case "level_weights":
		for _, f := range r[1:] {
			c.LevelWeights = append(c.LevelWeights, uint64(atoi(t, f)))
		}
	case "grade":
		c.Grades = append(c.Grades, forge.GradeRow{Grade: build.Grade(r[1]), Order: int(atoi(t, r[2])), Q: num.RatioFP(atoi(t, r[3]))})
	case "recipe":
		rc := forge.Recipe{Input: build.Grade(r[1]), Count: int(atoi(t, r[2]))}
		for _, f := range r[3:] {
			g, w, _ := strings.Cut(f, ":")
			rc.Output = append(rc.Output, forge.GradeWeight{Grade: build.Grade(g), Weight: uint64(atoi(t, w))})
		}
		c.Recipes = append(c.Recipes, rc)
	default:
		t.Fatalf("forge.txt: unknown key %s", r[0])
	}
}
