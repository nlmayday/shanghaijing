package reward_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// oldItem is a stack template only the old configuration has.
const oldItem = "item_old_t1"

// plainRow is a bundle without a main-quest package: version v grants
// cult cultivation and the given stacks (template, amount pairs).
func plainRow(id string, v, cult int64, stacks ...any) map[string]any {
	grants := []any{}
	for i := 0; i+1 < len(stacks); i += 2 {
		grants = append(grants, map[string]any{"item_id": stacks[i], "amount": stacks[i+1], "binding": "UNBOUND",
			"delivery": "DIRECT"})
	}
	return map[string]any{"id": id, "display_name_key": "loc.quest.reward." + id, "content_version": v,
		"cultivation_new": cult, "spirit_stone_new": int64(0), "item_grants": grants, "equipment_grants": []any{},
		"entitlements": []any{}, "budget_id": "BUD-QUEST/CULT-QUEST", "source_class": "QUEST"}
}

// oldTemplate is the item_templates row of oldItem.
var oldTemplate = map[string]any{"id": oldItem, "template_id": oldItem, "display_name_key": "loc.item.old.name",
	"icon_asset_id": "icon_item_old", "container": "BAG", "stack_limit_count": int64(99)}

// rulesWith binds a fresh Rules (a new process: it knows nothing of
// earlier configurations) over the formal configuration plus extra rows.
func rulesWith(t *testing.T, extra map[string][]map[string]any) reward.Rules {
	t.Helper()
	snap, b := formal(t)
	r, err := reward.BindRules(overlay{Snapshot: snap, extra: extra}, b.Econ.Params, b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func bundles(rows ...map[string]any) map[string][]map[string]any {
	return map[string][]map[string]any{reward.BundlesTable: rows}
}

func field(ev telemetry.Event, key string) (telemetry.Field, bool) {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return telemetry.Field{}, false
}

func wantFields(t *testing.T, ev telemetry.Event, strs map[string]string, instance int64) {
	t.Helper()
	for key, want := range strs {
		if f, ok := field(ev, key); !ok || f.Str != want {
			t.Errorf("%s = %q, want %q", key, f.Str, want)
		}
	}
	if f, ok := field(ev, "quest_instance_id"); !ok || f.Int != instance {
		t.Errorf("quest_instance_id %+v, want %d", f, instance)
	}
}

// ① A quest accepted under rb_v version 1 and submitted after a deploy to
// version 2 (a new Rules, version 1 not in memory) is rewarded exactly as
// at accept, with no fallback and no audit (总指挥 2026-12-15 option b).
func TestSubmitAfterRestartGrantsTheAcceptSnapshot(t *testing.T) {
	v := newEnv(t, capBag)
	v.rules = rulesWith(t, bundles(plainRow("rb_v", 1, 10, potion, int64(2))))
	v.completable(t, char, 500, "q_l", "rb_v")
	v.rules = rulesWith(t, bundles(plainRow("rb_v", 2, 20, potion, int64(5))))
	ok(t, v.submit(t, char, "s1", "q_l"))
	if got := v.cultivation(t, char); got != 10 {
		t.Errorf("cultivation %d, want the accept-time 10", got)
	}
	if got := v.pieces(t, char, potion, "BAG"); got != 2 {
		t.Errorf("%d potions, want the accept-time 2", got)
	}
	if evs := v.events.named(reward.EventVersionFallback); len(evs) != 0 {
		t.Errorf("fallback audited with every template still on line: %+v", evs)
	}
}

// ② A snapshot template taken off line by the time of the submit is
// replaced by the current version's corresponding grant (same position)
// and audited; the rest of the snapshot is granted as frozen and the
// offline template is never granted.
func TestSubmitReplacesAnOfflineTemplateWithAudit(t *testing.T) {
	v := newEnv(t, capBag)
	v.rules = rulesWith(t, map[string][]map[string]any{reward.BundlesTable: {plainRow("rb_v", 1, 10, oldItem, int64(3))},
		"item/item_templates": {oldTemplate}})
	v.completable(t, char, 500, "q_l", "rb_v")
	v.rules = rulesWith(t, bundles(plainRow("rb_v", 2, 20, potion, int64(4))))
	ok(t, v.submit(t, char, "s1", "q_l"))
	if got := v.cultivation(t, char); got != 10 {
		t.Errorf("cultivation %d, want the accept-time 10", got)
	}
	if got := v.pieces(t, char, potion, "BAG"); got != 4 {
		t.Errorf("%d potions, want the current corresponding 4", got)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1`, oldItem); n != 0 {
		t.Errorf("%d rows of the offline template", n)
	}
	evs := v.events.named(reward.EventVersionFallback)
	if len(evs) != 1 {
		t.Fatalf("%d fallback events, want 1", len(evs))
	}
	wantFields(t, evs[0], map[string]string{"quest_id": "q_l", "reward_version": "rb_v@1", "used_version": "rb_v@2",
		"frozen_item": oldItem, "used_item": potion}, 500)
}

// An offline snapshot template with no current grant at its position is
// dropped (never granted), audited with an empty used_item.
func TestSubmitDropsAnOfflineTemplateWithNothingCorresponding(t *testing.T) {
	v := newEnv(t, capBag)
	v.rules = rulesWith(t, map[string][]map[string]any{reward.BundlesTable: {plainRow("rb_v", 1, 10, oldItem, int64(3))},
		"item/item_templates": {oldTemplate}})
	v.completable(t, char, 500, "q_l", "rb_v")
	v.rules = rulesWith(t, bundles(plainRow("rb_v", 2, 20)))
	ok(t, v.submit(t, char, "s1", "q_l"))
	if n := v.int(t, `SELECT count(*) FROM items WHERE owner_character_id = $1`, char); n != 0 {
		t.Errorf("%d items granted, want none", n)
	}
	if got := v.cultivation(t, char); got != 10 {
		t.Errorf("cultivation %d, want the accept-time 10", got)
	}
	evs := v.events.named(reward.EventVersionFallback)
	if len(evs) != 1 {
		t.Fatalf("%d fallback events, want 1", len(evs))
	}
	wantFields(t, evs[0], map[string]string{"quest_id": "q_l", "reward_version": "rb_v@1", "used_version": "rb_v@2",
		"frozen_item": oldItem, "used_item": ""}, 500)
}

// oldMaterial is a refining material only the accept-time configuration
// has (the lianqi chapter's material then).
const oldMaterial = "mat_old_lq"

// A snapshot whose chapter material has gone off line is granted the
// current material of the same chapter, audited (rb_s: QR-S at node 1,
// one piece of lianqi credit).
func TestSubmitReplacesAnOfflineChapterMaterialWithAudit(t *testing.T) {
	v := newEnv(t, capBag)
	snap, b := formal(t)
	accept, err := reward.BindRules(overlay{Snapshot: snap, extra: map[string][]map[string]any{
		reward.BundlesTable: testBundles(t),
		"item/item_templates": {{"id": oldMaterial, "template_id": oldMaterial, "display_name_key": "loc.item.old.name",
			"icon_asset_id": "icon_item_old", "container": "BAG", "stack_limit_count": int64(999)}},
		"prod/refine_material": {{"id": "refine_old_lq", "material_id": oldMaterial, "realm": "lianqi"}}}},
		b.Econ.Params, b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	v.rules = accept
	v.completable(t, char, 500, "q_s", "rb_s")
	v.rules = rulesWith(t, bundles(testBundles(t)...)) // the restart: the old material is gone
	ok(t, v.submit(t, char, "s1", "q_s"))
	if got := v.pieces(t, char, mat, "BAG"); got != 1 {
		t.Errorf("%d %s, want the chapter's current material 1", got, mat)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1`, oldMaterial); n != 0 {
		t.Errorf("%d rows of the offline material", n)
	}
	evs := v.events.named(reward.EventVersionFallback)
	if len(evs) != 1 {
		t.Fatalf("%d fallback events, want 1", len(evs))
	}
	wantFields(t, evs[0], map[string]string{"quest_id": "q_s", "reward_version": "rb_s@1", "used_version": "rb_s@1",
		"frozen_item": oldMaterial, "used_item": mat}, 500)
}

// When the chapter has no on-line material at submit, the material is not
// granted and its credit not counted (an offline template is never
// granted); the rest of the snapshot is, and the drop is audited.
func TestSubmitDropsAChapterMaterialWithNothingOnLine(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_s", "rb_s")
	snap, b := formal(t)
	restarted, err := reward.BindRules(overlay{Snapshot: snap,
		extra:    map[string][]map[string]any{reward.BundlesTable: testBundles(t)},
		omit:     map[string]string{"item/item_templates": mat},
		testOnly: map[string]bool{reward.BundlesTable: true}}, b.Econ.Params, b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	v.rules = restarted
	ok(t, v.submit(t, char, "s1", "q_s"))
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1`, mat); n != 0 {
		t.Errorf("%d rows of the offline material", n)
	}
	if got := v.cultivation(t, char); got != pkg(t, "QR-S").Cultivation {
		t.Errorf("cultivation %d, want the snapshot's %d", got, pkg(t, "QR-S").Cultivation)
	}
	if n := v.int(t, `SELECT count(*) FROM reward_entitlements WHERE material_credit_milli > 0
		OR material_granted > 0`); n != 0 {
		t.Errorf("%d entitlements counted material", n)
	}
	evs := v.events.named(reward.EventVersionFallback)
	if len(evs) != 1 {
		t.Fatalf("%d fallback events, want 1", len(evs))
	}
	wantFields(t, evs[0], map[string]string{"quest_id": "q_s", "reward_version": "rb_s@1", "used_version": "rb_s@1",
		"frozen_item": mat, "used_item": ""}, 500)
}

// A row accepted before snapshots existed ("{}" with a bundle) is rewarded
// by the current version of its bundle, audited as a whole-bundle
// fallback (empty frozen_item).
func TestSubmitWithoutSnapshotFallsBackToCurrentVersion(t *testing.T) {
	v := newEnv(t, capBag)
	v.rules = rulesWith(t, bundles(plainRow("rb_v", 2, 20)))
	v.completableWith(t, char, 500, "q_l", "rb_v", []byte("{}"))
	ok(t, v.submit(t, char, "s1", "q_l"))
	if got := v.cultivation(t, char); got != 20 {
		t.Errorf("cultivation %d, want the current version's 20", got)
	}
	evs := v.events.named(reward.EventVersionFallback)
	if len(evs) != 1 {
		t.Fatalf("%d fallback events, want 1", len(evs))
	}
	wantFields(t, evs[0], map[string]string{"quest_id": "q_l", "reward_version": "rb_v@1", "used_version": "rb_v@2",
		"frozen_item": "", "used_item": ""}, 500)
}
