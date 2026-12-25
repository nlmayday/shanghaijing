package scene_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Monsters carry their template's behaviour inputs (monster_templates
// aggro_m, leash_m, skill_ids): 8 m, 20 m and the N01/N02 skill.
func TestMonsterBehaviourFromTemplate(t *testing.T) {
	_, _, tpl, f := w01Spawn(t)
	for id, skill := range map[string]build.SkillID{"m101": "n01_bite", "m102": "n01_punch", "m103": "n02_venom"} {
		e, err := f.Monster(tpl[id], geom.Pt{X: 78_000, Y: 60_000})
		if err != nil {
			t.Fatal(err)
		}
		if e.Mob.Aggro != 8000 || e.Mob.Leash != 20_000 || !slices.Equal(e.Mob.Skills, []build.SkillID{skill}) || e.Mob.State != entity.MobIdle {
			t.Fatalf("%s behaviour %+v", id, e.Mob)
		}
	}
}
