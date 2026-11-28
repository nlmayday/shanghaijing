package matrix

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// BKit forwards to the B-line packages and turns their failures (here:
// empty parameters) into errors instead of silent zero values; skills and
// basic attacks come from the skill table.
func TestBKitForwardsAndFails(t *testing.T) {
	var _ SourceKit = BKit{}
	k := BKit{
		Enhance: []num.BPS{0, 200},
		Skills:  skill.Params{Skills: []skill.Contract{{SkillID: "QMJ-A0", Route: skill.RouteBasic}, {SkillID: "QMJ-A1"}}},
		Basics:  map[build.ClassID]build.SkillID{"QMJ": "QMJ-A0"},
	}
	if _, err := k.Anchors(1); err == nil {
		t.Error("anchors without realm params")
	}
	if _, err := k.Naked(1, "QMJ"); err == nil {
		t.Error("bare body without realm params")
	}
	if _, err := k.Equipment(build.EquipmentInstance{EnhanceLevel: 1}); err == nil {
		t.Error("equipment without item params")
	}
	if _, err := k.Equipment(build.EquipmentInstance{EnhanceLevel: 5}); err == nil {
		t.Error("enhance level beyond the table")
	}
	if _, _, err := k.Soul(build.SoulInstance{SpeciesID: "qiongqi"}, anchorsOf(t, matrixFileFor(t), 1)); err == nil {
		t.Error("soul without soul params")
	}
	if c, err := k.Basic("QMJ"); err != nil || c.SkillID != "QMJ-A0" {
		t.Errorf("basic %+v %v", c, err)
	}
	if _, err := k.Basic("ZYW"); err == nil {
		t.Error("missing basic attack accepted")
	}
	if _, err := k.Skill("NOPE"); err == nil {
		t.Error("unknown skill accepted")
	}
	if src, trig, err := k.Sets(nil); err != nil && (src != nil || trig != nil) {
		t.Errorf("sets error with values: %v", err)
	}
}

func matrixFileFor(t *testing.T) matrixFile {
	t.Helper()
	_, f := load(t)
	return f
}
