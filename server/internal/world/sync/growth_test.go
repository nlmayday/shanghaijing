package sync_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
)

// P2-B09: the snapshot's SelfState.cultivation is the loaded progress;
// without one it is left out.
func TestSnapshotCultivation(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	pl.Skills.Node = 4
	pl.Skills.Progress = port.Progress{Version: 7, Node: 4, Cultivation: 3500, Required: 3500, Ready: true, Enabled: true,
		NameKey: "loc.realm.node_04.name"}
	pl.Skills.ProgressLoaded = true
	pl.Skills.NextUnlocks = []string{"qmj_a4"}
	w.step(nil, nil, nil)
	fr := w.dl.take("c1")
	if len(fr) == 0 {
		t.Fatal("no snapshot")
	}
	c := fr[0].GetWorldSnapshot().GetSelf().GetCultivation()
	if c.GetRealmNode() != 4 || c.GetCultivation() != 3500 || c.GetCultivationRequired() != 3500 || !c.GetBreakthroughReady() ||
		c.GetNodeNameKey() != "loc.realm.node_04.name" || !c.GetBreakthroughEnabled() ||
		len(c.GetNextUnlockIds()) != 1 || c.GetNextUnlockIds()[0] != "qmj_a4" {
		t.Fatalf("cultivation %v", c)
	}
	if got := wsync.Cultivation(&entity.Entity{}); got != nil {
		t.Errorf("unloaded progress gives %v", got)
	}
}

// P2-C12b: CultivationState.next_node is the progress's Next (0 on the
// last node).
func TestCultivationNextNode(t *testing.T) {
	for _, next := range []build.Node{5, 0} {
		e := &entity.Entity{}
		e.Skills.Progress = port.Progress{Version: 1, Node: 4, Next: next}
		e.Skills.ProgressLoaded = true
		if got := wsync.Cultivation(e).GetNextNode(); got != uint32(next) {
			t.Errorf("Next %d gives next_node %d", next, got)
		}
	}
}

// CultivationState.cultivation_full is the progress's Full, as read.
func TestCultivationFull(t *testing.T) {
	for _, full := range []bool{true, false} {
		e := &entity.Entity{}
		e.Skills.Progress = port.Progress{Version: 1, Node: 4, Cultivation: 3500, Required: 3500, Full: full}
		e.Skills.ProgressLoaded = true
		if got := wsync.Cultivation(e).GetCultivationFull(); got != full {
			t.Errorf("Full %v gives cultivation_full %v", full, got)
		}
	}
}
