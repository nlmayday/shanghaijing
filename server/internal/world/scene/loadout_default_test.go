package scene_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// ISS-351: a character with no saved loadout enters with the default bar
// (rules/skill.DefaultBar, the same the loadout domain starts a switch
// from); after a committed manual switch the reloaded bar is the kept
// skills, not an empty bar.

func (r *loadoutRig) joinNew(t *testing.T, c port.CharacterID, node build.Node, lo entity.Loadout) *entity.Entity {
	t.Helper()
	_, b, _ := combatKit(t)
	an, _ := realm.Anchors(b.Realm.Params, node)
	lo.Class, lo.Node, lo.Basic = "qmj", node, "qmj_a0"
	j, err := r.sc.Join(r.next(), scene.Arrival{Character: c, Conn: port.ConnID("c" + string(rune('0'+c))), Anchors: an,
		Realm:   attrs.Realm{Params: b.Realm.Params, Node: node, Class: "qmj", Base: formalCombat.base},
		Loadout: lo, Spawn: mapdata.Spot{Center: inCamp}})
	if err != nil {
		t.Fatal(err)
	}
	return j.Entity
}

// The world's fill is the default bar at every node, under either manual.
func TestJoinFillsDefaultBar(t *testing.T) {
	r := newLoadoutRig(t)
	bk, _, _ := combatKit(t)
	c := port.CharacterID(20)
	for _, manual := range []build.ManualID{"qmj_sha", "qmj_qing"} {
		for node := build.Node(1); node <= 6; node++ {
			e := r.joinNew(t, c, node, entity.Loadout{Manual: manual})
			want := skill.DefaultBar(bk.Skill(), "qmj", manual, node)
			if len(want) == 0 || !slices.Equal(e.Skills.Bar, want) {
				t.Fatalf("%s node %d: bar %v, want default %v", manual, node, e.Skills.Bar, want)
			}
			c++
		}
	}
}

// A saved bar, even an empty one, is not filled.
func TestJoinKeepsSavedBar(t *testing.T) {
	r := newLoadoutRig(t)
	e := r.joinNew(t, 30, 4, entity.Loadout{Manual: "qmj_sha", LoadoutSaved: true, LoadoutVersion: 1})
	if len(e.Skills.Bar) != 0 {
		t.Fatalf("saved empty bar filled: %v", e.Skills.Bar)
	}
}

// The bug of 2026-12-26: a never-saved node-4 qmj switches sha → qing; the
// reloaded loadout keeps the bar the player saw.
func TestSwitchReloadKeepsFilledBar(t *testing.T) {
	r := newLoadoutRig(t)
	bk, _, _ := combatKit(t)
	e := r.joinNew(t, 40, 4, entity.Loadout{Manual: "qmj_sha"})
	seen := slices.Clone(e.Skills.Bar)
	start := skill.DefaultBar(bk.Skill(), "qmj", "qmj_sha", 4)
	kept := skill.FitBar(bk.Skill(), build.Loadout{Node: 4, Class: "qmj", Manual: "qmj_qing", SkillBar: start})
	r.sc.LoadoutLoaded(r.next(), 40, port.SavedLoadout{Version: 1, Found: true, Manual: "qmj_qing", Bar: kept}, nil)
	want := []build.SkillID{"qmj_a1", "qmj_a2", "qmj_a3"}
	if !slices.Equal(seen, want) || !slices.Equal(e.Skills.Bar, want) || e.Skills.Manual != "qmj_qing" {
		t.Fatalf("seen %v, after the switch %v %s, want %v", seen, e.Skills.Bar, e.Skills.Manual, want)
	}
}
