package main

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

func TestEliteTargetPicksTheLiveEliteAtTheNode(t *testing.T) {
	views := map[uint64]eliteView{
		9: {template: "m104", node: 2, alive: true},
		4: {template: "m104", node: 2, alive: true},
		3: {template: "m104", node: 2, alive: false},
		2: {template: "m104", node: 1, alive: true},
		1: {template: "m101", node: 2, alive: true},
	}
	if id, ok := eliteTarget(views, "m104", 2); !ok || id != 4 {
		t.Errorf("eliteTarget = %d %v, want the lowest live m104 at node 2 (4)", id, ok)
	}
	if _, ok := eliteTarget(views, "m104", 3); ok {
		t.Error("no m104 at node 3, want none")
	}
	if _, ok := eliteTarget(nil, "m104", 2); ok {
		t.Error("nothing in view, want none")
	}
	// monsters' appearances leave realm_node unset (0): unknown, not another node
	unsent := map[uint64]eliteView{52: {template: "m104", alive: true}, 1: {template: "m101", alive: true}}
	if id, ok := eliteTarget(unsent, "m104", 2); !ok || id != 52 {
		t.Errorf("eliteTarget with realm_node unset = %d %v, want 52", id, ok)
	}
}

func TestPanelDiffComparesEveryWantedStat(t *testing.T) {
	want := map[attr.StatID]attr.StatValue{
		"ATK": {Effective: 100}, "HP_MAX": {Effective: 1461}, "DEF": {Effective: 50},
	}
	got := []*pb.StatEntry{
		{StatId: "ATK", Value: 100}, {StatId: "HP_MAX", Value: 1400}, {StatId: "EXTRA", Value: 7},
	}
	same, diff := panelDiff(got, want)
	if same != 1 {
		t.Errorf("same = %d, want 1", same)
	}
	wantDiff := []string{"DEF missing (sim 50)", "HP_MAX dev 1400 sim 1461"}
	if !slices.Equal(diff, wantDiff) {
		t.Errorf("diff = %q, want %q", diff, wantDiff)
	}
	if same, diff := panelDiff([]*pb.StatEntry{{StatId: "ATK", Value: 100}}, map[attr.StatID]attr.StatValue{"ATK": {Effective: 100}}); same != 1 || len(diff) != 0 {
		t.Errorf("equal panel: same %d diff %q", same, diff)
	}
}

func TestBarSlotsPutsTheBarFirstAndClearsTheRest(t *testing.T) {
	got, err := barSlots([]string{"x", "", "y", "z"}, []string{"a1", "a2"})
	if err != nil || !slices.Equal(got, []string{"a1", "a2", "", ""}) {
		t.Errorf("barSlots = %q %v", got, err)
	}
	if _, err := barSlots([]string{""}, []string{"a1", "a2"}); err == nil {
		t.Error("bar longer than the slots: want an error")
	}
}

func TestViewSummaryListsMonstersByID(t *testing.T) {
	views := map[uint64]eliteView{
		7: {kind: pb.EntityKind_ENTITY_KIND_MONSTER, template: "m104", node: 2, alive: true},
		3: {kind: pb.EntityKind_ENTITY_KIND_MONSTER, template: "m101", node: 1, alive: false},
		5: {kind: pb.EntityKind_ENTITY_KIND_PLAYER},
	}
	ents := map[uint64]geom.Pt{7: {X: 118_000, Y: 72_000}, 3: {X: 1_500, Y: 2_000}}
	want := "monsters [3 m101@1 dead (1.5,2.0); 7 m104@2 (118.0,72.0)], players 1"
	if got := viewSummary(views, ents); got != want {
		t.Errorf("viewSummary = %q, want %q", got, want)
	}
}

func TestGMOverridesSplitTheAverageAttack(t *testing.T) {
	ruler := []attr.Source{
		{Stat: "ATK_AVG", Raw: 120}, {Stat: "HP_MAX", Raw: 300}, {Stat: "ATK_MIN", Raw: 5}, {Stat: "DEF", Raw: 40},
	}
	got := gmOverrides(ruler)
	want := map[string]int64{"ATK_MIN": 125, "ATK_MAX": 120, "HP_MAX": 300, "DEF": 40}
	if len(got) != len(want) {
		t.Fatalf("overrides %v, want %v", got, want)
	}
	for i, e := range got {
		if want[e.GetStatId()] != e.GetValue() {
			t.Errorf("%s = %d, want %d", e.GetStatId(), e.GetValue(), want[e.GetStatId()])
		}
		if i > 0 && got[i-1].GetStatId() >= e.GetStatId() {
			t.Errorf("overrides not sorted by stat: %v", got)
		}
	}
}
