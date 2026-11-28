package bind

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

var (
	itemTestdata  = filepath.Join("..", "..", "rules", "item", "testdata")
	forgeTestdata = filepath.Join("..", "..", "rules", "forge", "testdata")
)

// The item package binds from the formal configuration and agrees with the
// B line's base table, affix table and roll table (P0-D11, item).
func TestItemBindsFromFormalConfig(t *testing.T) {
	b := Bind(formalSnapshot(t))
	if err := b.Err(Item); err != nil {
		t.Fatalf("item: %v", err)
	}
	p := b.Item.Params
	base := map[string]item.AxisValues{}
	for _, s := range p.BaseStats {
		base[fmt.Sprintf("%d/%s", s.Node, s.Slot)] = s.Stats
	}
	for _, r := range txtRows(t, filepath.Join(itemTestdata, "base_stats.txt")) {
		key := r[0] + "/" + r[1]
		want := item.AxisValues{Attack: mustInt(t, r[2]), HP: mustInt(t, r[3]), Defense: mustInt(t, r[4])}
		if base[key] != want {
			t.Errorf("base %s = %+v, want %+v", key, base[key], want)
		}
	}
	coefs := map[string]int64{}
	for _, a := range p.Affixes {
		coefs[configKey(string(a.Affix))] = int64(a.CostCoef)
	}
	for _, r := range txtRows(t, filepath.Join(itemTestdata, "affixes.txt")) {
		if got := coefs[configKey(r[0])]; got != mustInt(t, r[9]) {
			t.Errorf("affix %s cost coefficient %d, want %s", r[0], got, r[9])
		}
	}
	for _, r := range txtRows(t, filepath.Join(itemTestdata, "roll.txt")) {
		if r[0] == "scheme" && r[1] == "natural" {
			w := p.AptitudeSchemes[SchemeNatural]
			for i, s := range r[2:] {
				if i >= len(w) || int64(w[i]) != mustInt(t, s) {
					t.Errorf("natural aptitude weights %v, want %v", w, r[2:])
					break
				}
			}
		}
	}
	if c := p.AptitudeSchemes[SchemeCrafted]; len(c) == 0 || c[len(c)-1] != 0 {
		t.Errorf("crafted scheme %v must exclude the natural-limit band", c)
	}
	tpl := p.Templates[0]
	for _, scheme := range []item.AptitudeScheme{SchemeNatural, SchemeCrafted} {
		res, err := item.Generate(p, item.GenerateRequest{GenEventID: 7, Template: tpl.Template, Slot: tpl.Slot, ItemLevel: 1,
			Grade: "bao", AptitudeScheme: scheme}, contract.PlatformStreams{})
		if err != nil {
			t.Errorf("generate %s with %s: %v", tpl.Template, scheme, err)
			continue
		}
		_ = res
	}
	if len(b.Gaps[Item]) == 0 {
		t.Error("item gaps (affix conditions, effect components) not reported")
	}
}

// The forge package binds from the formal configuration and reproduces the
// B line's enhance and craft expectations, including BG-08 (P0-D11, forge).
func TestForgeBindsFromFormalConfig(t *testing.T) {
	b := Bind(formalSnapshot(t))
	if err := b.Err(Forge); err != nil {
		t.Fatalf("forge: %v", err)
	}
	p := b.Forge.Params
	c, err := forge.SetEnhanceCost(p, 20, 0, 12)
	if err != nil || c.Materials != 1147 || c.StoneBase != 13764 || c.Stone != 55056 {
		t.Errorf("BG-08 node 20 full set +0→+12 %+v %v, want 1147 / 13764 / 55056", c, err)
	}
	for _, f := range txtRows(t, filepath.Join(forgeTestdata, "enhance_expect.txt")) {
		if f[0] == "slot20" {
			continue
		}
		c, err := forge.SetEnhanceCost(p, build.Node(mustInt(t, f[0])), 0, 12)
		if err != nil || c.Materials != mustInt(t, f[1]) || c.StoneBase != mustInt(t, f[2]) {
			t.Errorf("node %s enhance %+v %v, want %s/%s", f[0], c, err, f[1], f[2])
		}
	}
	for _, f := range txtRows(t, filepath.Join(forgeTestdata, "craft_expect.txt")) {
		if f[0] != "craft" && f[0] != "reforge" {
			continue
		}
		n := build.Node(mustInt(t, f[1]))
		var mats, stone int64
		for _, s := range p.Slots {
			cost := forge.CraftCost
			if f[0] == "reforge" {
				cost = forge.ReforgeCost
			}
			cc, err := cost(p, n, s.Slot)
			if err != nil {
				t.Fatal(err)
			}
			mats, stone = mats+cc.Materials, stone+cc.StoneBase
		}
		if mats != mustInt(t, f[2]) || stone != mustInt(t, f[3]) {
			t.Errorf("%s node %d = %d/%d, want %s/%s", f[0], n, mats, stone, f[2], f[3])
		}
	}
	if p.Craft.AptitudeScheme != SchemeCrafted || len(p.Craft.LevelWeights) == 0 || len(p.Craft.Recipes) != 3 {
		t.Errorf("craft %+v", p.Craft)
	}
}
