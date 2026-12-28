package formal

import (
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// ISS-371 (总指挥 2026-12-28): on the formal configuration every quest
// objective point is clear of the aggro reach of elite-or-higher monsters
// and of monsters spawned above the quest's acceptance node
// (CFG-X-QUEST-AGGRO), except the pairs pending the controller's ruling
// (check_targets quest_aggro_pending, warnings). The closest passing pairs are logged so a later change can
// see how much room is left.
func TestISS371QuestPointsClearOfDangerousAggro(t *testing.T) {
	dir := filepath.Join(repoData, "schema")
	reg, err := schema.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	targets, machines, err := check.LoadSupport(dir)
	if err != nil {
		t.Fatal(err)
	}
	maps, err := mapsrc.Load(reg, filepath.Join(repoData, "maps"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := &check.Context{Snap: snap(t), Schemas: reg, Targets: targets, StateMachines: machines, Maps: maps}
	c, ok := check.Default().Get(check.ExtraQuestAggro)
	if !ok {
		t.Fatalf("%s not registered", check.ExtraQuestAggro)
	}
	if reason := c.Requires(ctx); reason != "" {
		t.Fatalf("%s disabled: %s", check.ExtraQuestAggro, reason)
	}
	warned := 0
	for _, f := range c.Run(ctx) {
		if f.Blocking {
			t.Errorf("%s", f)
			continue
		}
		warned++
		t.Logf("%s", f)
	}
	t.Logf("%d pairs pending the controller's ruling (%d entries in quest_aggro_pending)", warned, len(targets.QuestAggroPending))
	pairs, err := check.QuestAggroPairs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) == 0 {
		t.Fatal("no quest point / dangerous spawn pair evaluated: the check sees nothing")
	}
	var clear []check.AggroPair
	for _, p := range pairs {
		if p.Pass {
			clear = append(clear, p)
		}
	}
	for i, p := range clear[:min(5, len(clear))] {
		t.Logf("closest passing #%d: %s", i+1, p)
	}
}
