package reward_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

// The formal configuration and the test bundles bind; a package bundle
// binds its formula amounts, chapter and material, and the stash holds 50
// entries (15 §9.1).
func TestBindRules(t *testing.T) {
	r, err := bindRules(t, testBundles(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Capacity() != 50 {
		t.Errorf("capacity %d", r.Capacity())
	}
	b, ok := r.Bundle("rb_s")
	if !ok || b.Package != econ.QuestPackageID("QR-S") || b.MaterialMilli != 1000 || b.Chapter != "lianqi" ||
		b.Material != mat || b.CultAccount != "CULT-QUEST" {
		t.Errorf("rb_s %+v", b)
	}
	e, _ := r.Bundle("rb_e")
	if e.MaterialMilli != 0 || e.Material != "" || len(e.Equipment) != 1 || len(e.Awaiting) != 1 {
		t.Errorf("rb_e %+v", e)
	}
	if _, ok := r.Bundle("bundle_starter_qr_e"); !ok {
		t.Error("formal bundle not bound")
	}
}

// A package bundle whose stated amounts differ from the formula does not
// bind (25 §2: the formula is the authority).
func TestBindRulesRefusesOffFormulaPackage(t *testing.T) {
	for _, key := range []string{"cultivation_new", "spirit_stone_new"} {
		row := bundleRow(t, "rb_bad", "QR-L", nil)
		row[key] = row[key].(int64) + 1
		if _, err := bindRules(t, []map[string]any{row}); err == nil {
			t.Errorf("%s off by one bound", key)
		}
	}
	row := bundleRow(t, "rb_bad", "QR-L", potions(1))
	row["item_grants"] = []any{map[string]any{"item_id": "eq_lq_robe", "amount": int64(1), "delivery": "DIRECT"}}
	if _, err := bindRules(t, []map[string]any{row}); err == nil {
		t.Error("an equipment template bound as a stack grant")
	}
}
