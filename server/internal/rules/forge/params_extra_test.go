package forge

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// loadExtra handles forge.txt keys of later tasks.
func loadExtra(t *testing.T, p *Params, r []string) {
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
func loadCraft(t *testing.T, p *Params, r []string) {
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
		c.Grades = append(c.Grades, GradeRow{Grade: build.Grade(r[1]), Order: int(atoi(t, r[2])), Q: num.RatioFP(atoi(t, r[3]))})
	case "recipe":
		rc := Recipe{Input: build.Grade(r[1]), Count: int(atoi(t, r[2]))}
		for _, f := range r[3:] {
			g, w, _ := strings.Cut(f, ":")
			rc.Output = append(rc.Output, GradeWeight{Grade: build.Grade(g), Weight: uint64(atoi(t, w))})
		}
		c.Recipes = append(c.Recipes, rc)
	default:
		t.Fatalf("forge.txt: unknown key %s", r[0])
	}
}
