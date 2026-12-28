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
	for _, f := range c.Run(ctx) {
		t.Errorf("%s", f)
	}
	if len(targets.QuestAggroPending) != 0 {
		t.Errorf("quest_aggro_pending %v, want empty (ISS-371 ruling ⑤)", targets.QuestAggroPending)
	}
	pairs, err := check.QuestAggroPairs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) == 0 {
		t.Fatal("no quest point / dangerous spawn pair evaluated: the check sees nothing")
	}
	var clear []check.AggroPair
	for _, p := range pairs {
		switch {
		case p.Pass:
			clear = append(clear, p)
		case !p.Exempt || p.Marker != "int_qh_mq106_3" || p.Group != "qingqiu_region_boss":
			t.Errorf("unexpected exemption %s", p)
		}
	}
	for i, p := range clear[:min(5, len(clear))] {
		t.Logf("closest passing #%d: %s", i+1, p)
	}
}

// ISS-371 (总指挥 2026-12-28): on every map source every fixed spawn point
// lies inside its band circle with map_rules.spawn_band_point_margin_m to
// spare (CFG-X-SPAWN-BAND), so the minimap shows where the monsters are.
func TestISS371SpawnBandsHoldTheirPoints(t *testing.T) {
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
	c, ok := check.Default().Get(check.ExtraSpawnBand)
	if !ok {
		t.Fatalf("%s not registered", check.ExtraSpawnBand)
	}
	for _, f := range c.Run(ctx) {
		t.Errorf("%s", f)
	}
	if bands := check.SpawnBands(maps); len(bands) < 9 {
		t.Errorf("%d spawn bands found, want the 3 bands of each of w01, w02, w03", len(bands))
	}
}
