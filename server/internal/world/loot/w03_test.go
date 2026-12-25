package loot

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// w03Engagement is a death of a W03 赤炎山 normal monster at its spawn node
// 9 (node_lo; 10 §3.3), first-hit owned by ownerChar.
func w03Engagement(death uint64, template, profile string) Engagement {
	e := engagement(death, profile, 9)
	e.Source.MapID, e.Source.MapInstance, e.Source.Region, e.Source.MonsterTemplateID = "w03", "w03#1", "chiyan", template
	return e
}

// M301–M303 drop through the normal pipeline from the formal configuration:
// the normal profile (10 §9), 金丹 normal-kill cultivation 40 and a spirit
// stone grant every kill (00 §2, 11 §4), 金丹 material on a material
// success, and some equipment over many deaths at the 2% rate.
func TestW03MonstersDropThroughTheNormalProfile(t *testing.T) {
	_, r := repoConfig(t)
	for _, m := range []string{"m301", "m302", "m303"} {
		p, ok := r.ProfileOf(m)
		if !ok || p.ID != "normal" {
			t.Fatalf("%s loot profile %+v %v, want normal", m, p, ok)
		}
		equips, mats := 0, 0
		for death := uint64(1); death <= 400; death++ {
			pl := plan(t, r, w03Engagement(death, m, p.ID))
			if len(pl.Grants) != 1 || pl.Grants[0].CharacterID != ownerChar || pl.Grants[0].Cultivation != 40 || pl.Grants[0].SpiritStone <= 0 {
				t.Fatalf("%s death %d: grants %+v, want one owner grant of 40 cultivation and some spirit stone", m, death, pl.Grants)
			}
			for _, d := range pl.Drops {
				switch d.Kind {
				case lootplan.RollEquipment:
					equips++
					if d.Equipment == nil {
						t.Fatalf("%s death %d: equipment drop without equipment row", m, death)
					}
				case lootplan.RollMaterial:
					mats++
				}
			}
		}
		if equips == 0 || mats == 0 {
			t.Fatalf("%s: %d equipment and %d material drops in 400 deaths", m, equips, mats)
		}
		t.Logf("%s: %d equipment, %d material drops in 400 deaths", m, equips, mats)
	}
}
