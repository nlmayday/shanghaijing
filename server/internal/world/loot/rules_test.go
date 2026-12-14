package loot

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// The rules read every loot profile's strategy, protection and first-hit
// release from data/config (ISS-290, ISS-291), the ground lifetimes from
// account/inventory_rules and the spirit stone wallet currency.
func TestRulesFromRepositoryConfig(t *testing.T) {
	_, r := repoConfig(t)
	want := map[string]Profile{
		"normal":      {ID: "normal", Tier: "NORMAL", Rule: lootplan.RuleFirstHit, ProtectionMs: 10000, FirstHitReleaseMs: 12000},
		"rare":        {ID: "rare", Tier: "RARE", Rule: lootplan.RuleFirstHit, ProtectionMs: 10000, FirstHitReleaseMs: 12000},
		"elite":       {ID: "elite", Tier: "ELITE", Rule: lootplan.RuleFirstHit, ProtectionMs: 10000, FirstHitReleaseMs: 12000},
		"region_boss": {ID: "region_boss", Tier: "REGION_BOSS", Rule: lootplan.RuleContribution, ProtectionMs: 10000},
	}
	for id, w := range want {
		if got, ok := r.Profiles[id]; !ok || got != w {
			t.Errorf("profile %s = %+v, %v; want %+v", id, got, ok, w)
		}
	}
	if _, ok := r.Profiles[gamedata.EmptyLootProfileID]; ok {
		t.Error("the empty P1 placeholder profile must not be a loot profile")
	}
	if r.GroundTTL != (GroundTTL{EquipmentMs: 120000, MaterialMs: 60000, ConsumableMs: 60000, QuestItemMs: 60000}) {
		t.Errorf("ground TTL = %+v", r.GroundTTL)
	}
	if r.Currency != "spirit_stone" || r.ConfigHash == "" {
		t.Errorf("currency %q, config hash %q", r.Currency, r.ConfigHash)
	}
	if r.Loot.FormulaVersion == "" || r.Item.FormulaVersion == "" {
		t.Error("loot or item params not bound")
	}
}

// A FIRST_HIT profile without its release window is a startup error, not
// a value written in code.
func TestRulesMissingReleaseIsAnError(t *testing.T) {
	snap, _ := repoConfig(t)
	src := dropField{Source: snap, table: "loot/loot_profiles", field: "first_hit_release_ms_ref", row: "rare"}
	if _, err := RulesFrom(src); !errors.Is(err, ErrConfig) {
		t.Fatalf("err = %v, want ErrConfig", err)
	}
	src.field = "protection_ms_ref"
	if _, err := RulesFrom(src); !errors.Is(err, ErrConfig) {
		t.Fatalf("err = %v, want ErrConfig", err)
	}
}

// dropField removes one field of one row of a table.
type dropField struct {
	bind.Source
	table, field, row string
}

func (d dropField) ActiveRows(table string) []map[string]any {
	rows := d.Source.ActiveRows(table)
	if table != d.table {
		return rows
	}
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		cp := make(map[string]any, len(r))
		for k, v := range r {
			if !(k == d.field && r["id"] == d.row) {
				cp[k] = v
			}
		}
		out[i] = cp
	}
	return out
}
