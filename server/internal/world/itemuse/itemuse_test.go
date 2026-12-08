package itemuse_test

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/itemuse"
)

func formal(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "data")
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))}).Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// P2-A16: the potions' use rules come from item/item_templates: effect,
// shared cooldown group and its length (ITEM-CONSUMABLES-V1
// potion_cooldown_ms 30 s), realm tier. Only recovery potions have a rule;
// the recall talisman and the help flare wait for later tasks.
func TestFormalPotionRules(t *testing.T) {
	r, err := itemuse.Bind(formal(t))
	if err != nil {
		t.Fatal(err)
	}
	hp, ok := r.Use("item_hp_potion_t1")
	if !ok || hp.Effect != "potion_hp_regen" || hp.Group != "CONSUMABLE" || hp.Cooldown != 30_000 || hp.Tier != 1 {
		t.Fatalf("hp t1 %+v %v", hp, ok)
	}
	mp, ok := r.Use("item_mp_potion_t5")
	if !ok || mp.Effect != "potion_mp_regen" || mp.Group != hp.Group || mp.Tier != 5 {
		t.Fatalf("mp t5 %+v %v", mp, ok)
	}
	for _, id := range []string{"item_return_talisman", "item_help_flare", "mat_ref_lq", "nope"} {
		if _, ok := r.Use(id); ok {
			t.Errorf("%s has a use rule", id)
		}
	}
}
