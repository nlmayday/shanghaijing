package sim

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// The range recheck of P2-A10 (ISS-375) sets a range character up as the
// kill-time cell's G1 player: the same manual and bar, and the ruler
// equipment as the three fixed sources the sim wears (a GM attribute
// override is the same kind of source), so the range panel can be held
// against the sim's.
func TestG1RangeSetupMatchesTheKillTimeCell(t *testing.T) {
	e := formalCombat(t)
	got, err := G1RangeSetup(e, "qmj", 2)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := e.ttkCombatants(ttkCell{Node: 2, MonsterNode: 2, Tier: "ELITE", Loadout: loadG1,
		Class: ttkClass{Class: "qmj", Manual: got.Manual}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Manual != "qmj_sha" {
		t.Errorf("manual %s, want qmj_sha (the class's first manual)", got.Manual)
	}
	if !slices.Equal(got.Bar, cs[0].Loadout.SkillBar) || len(got.Bar) == 0 {
		t.Errorf("bar %v, want %v", got.Bar, cs[0].Loadout.SkillBar)
	}
	if len(got.Panel.Stats) == 0 || len(got.Panel.Stats) != len(cs[0].Panel.Stats) {
		t.Errorf("panel has %d stats, want %d", len(got.Panel.Stats), len(cs[0].Panel.Stats))
	}
	for id, v := range cs[0].Panel.Stats {
		if got.Panel.Stats[id].Effective != v.Effective {
			t.Errorf("%s %d, want %d", id, got.Panel.Stats[id].Effective, v.Effective)
		}
	}
	want := map[attr.StatID]bool{attr.StatAtkAverage: true, attr.StatHPMax: true, attr.StatDef: true}
	for _, s := range got.Ruler {
		if !want[s.Stat] || s.Kind != attr.KindFixed || s.Layer != attr.LayerPermanent || !strings.HasPrefix(string(s.ID), "ruler.") {
			t.Errorf("ruler source %+v", s)
		}
		delete(want, s.Stat)
	}
	if len(want) != 0 {
		t.Errorf("ruler sources missing %v", want)
	}
	if _, err := G1RangeSetup(e, build.ClassID("nope"), 2); err == nil {
		t.Error("unknown class: want an error")
	}
}
