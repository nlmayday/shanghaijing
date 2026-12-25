package bind

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// ISS-305① (总指挥 2026-12-14) pointed every class's starting_bundle_id at
// the starter bundle until the forced tutorial went live; since 2026-12-25
// the formal data has none (the weapon comes from tutorial step 3), so the
// mechanism is tested on a copy that points the classes back at the
// starter bundle, which holds only the QR-E class weapon of 25 §3 — node 1,
// 灵品, aptitude 1.00, one T1 qualified affix — bound to the character.
// The weapon is the class's node-1 weapon template; "already has a class
// weapon" looks at every weapon template the class may wear; the qualified
// families are those of the class's first manual at the weapon slot.
func TestBindStarterFormal(t *testing.T) {
	snap := formalSnapshot(t)
	b := Bind(snap)
	if !b.Item.OK() {
		t.Fatalf("item: %v", b.Item.Err)
	}
	if kits, err := BindStarter(snap, b.Item.Params); err != nil || len(kits) != 0 {
		t.Fatalf("formal data binds %d starter kits (%v), want none once the tutorial is live", len(kits), err)
	}
	kits, err := BindStarter(newStarterSource(snap), b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	want := map[build.ClassID]struct {
		template build.TemplateID
		manual   string
	}{"qmj": {"eq_lq_wpn_qm", "qmj_sha"}, "zyw": {"eq_lq_wpn_zy", "zyw_jin"}, "bcd": {"eq_lq_wpn_bc", "bcd_du"},
		"wly": {"eq_lq_wpn_wl", "wly_qi"}}
	if len(kits) != len(want) {
		t.Fatalf("%d classes, want %d", len(kits), len(want))
	}
	for class, w := range want {
		k, ok := kits[class]
		if !ok {
			t.Fatalf("no starter kit for %s", class)
		}
		if k.Bundle != "bundle_starter_qr_e" || k.Template != w.template || k.NameKey != "loc.item."+string(w.template)+".name" {
			t.Errorf("%s: bundle %q template %q name %q", class, k.Bundle, k.Template, k.NameKey)
		}
		if k.Gen != (StarterGen{Node: 1, Grade: "ling", Aptitude: 10000, AffixCount: 1, AffixTier: 1}) {
			t.Errorf("%s: generation %+v", class, k.Gen)
		}
		if len(k.Weapons) != 5 || !slices.Contains(k.Weapons, w.template) {
			t.Errorf("%s: weapons %v", class, k.Weapons)
		}
		for _, wp := range k.Weapons {
			if !strings.HasSuffix(string(wp), string(w.template)[len("eq_lq"):]) {
				t.Errorf("%s: weapon %s is not a %s weapon", class, wp, class)
			}
		}
		if len(k.Qualified) == 0 || !slices.Contains(k.Qualified, "aff_atk") {
			t.Errorf("%s: qualified %v (first manual %s)", class, k.Qualified, w.manual)
		}
	}
}

// A bundle whose equipment grant is not the class weapon with a tutorial
// generation, or a class pointing to a missing bundle, does not bind.
func TestBindStarterRejects(t *testing.T) {
	snap := formalSnapshot(t)
	b := Bind(snap)
	cases := map[string]func(*starterSource){
		"missing bundle":  func(s *starterSource) { s.classes[0]["starting_bundle_id"] = "bundle_nope" },
		"no tutorial gen": func(s *starterSource) { delete(s.grant(), "tutorial_gen") },
		"not class rule":  func(s *starterSource) { s.grant()["class_rule"] = "FIXED" },
		"not STARTER":     func(s *starterSource) { s.bundles[0]["source_class"] = "QUEST" },
	}
	for name, mutate := range cases {
		s := newStarterSource(snap)
		mutate(s)
		if _, err := BindStarter(s, b.Item.Params); err == nil {
			t.Errorf("%s: bound", name)
		}
	}
}

// starterSource is the formal snapshot with editable copies of the classes
// and reward bundles.
type starterSource struct {
	Source
	classes, bundles []map[string]any
}

func newStarterSource(src Source) *starterSource {
	cp := func(rows []map[string]any) []map[string]any {
		out := make([]map[string]any, len(rows))
		for i, r := range rows {
			out[i] = map[string]any{}
			for k, v := range r {
				out[i][k] = v
			}
		}
		return out
	}
	s := &starterSource{Source: src, classes: cp(src.ActiveRows(classesTable)), bundles: cp(src.ActiveRows(rewardBundlesTable))}
	g := s.bundles[0]["equipment_grants"].([]any)[0].(map[string]any)
	ng := map[string]any{}
	for k, v := range g {
		ng[k] = v
	}
	s.bundles[0]["equipment_grants"] = []any{ng}
	for _, c := range s.classes { // the formal data withdrew it (2026-12-25)
		c["starting_bundle_id"] = "bundle_starter_qr_e"
	}
	return s
}

func (s *starterSource) grant() map[string]any {
	return s.bundles[0]["equipment_grants"].([]any)[0].(map[string]any)
}

func (s *starterSource) ActiveRows(table string) []map[string]any {
	switch table {
	case classesTable:
		return s.classes
	case rewardBundlesTable:
		return s.bundles
	}
	return s.Source.ActiveRows(table)
}
