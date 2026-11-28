package formal

import (
	"slices"
	"sort"
	"testing"
)

// DEC-2026-092 data batch: ruler_loadout (23 §3, §5, §6; 07 §6; 08 §6, §10).
// The affix placement rule is: units are placed one by one on the eligible
// slot with the largest remaining affix budget (07 §6 table), skipping slots
// already at the quality's affix-count cap and slots that already hold the
// same affix; see place for ties and backtracking.

const rulerTable = "combat/builds/ruler_loadout"

func rulerRows(t *testing.T, kind string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, r := range table(t, rulerTable) {
		if str(r["kind"]) == kind {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		t.Fatalf("%s has no %s rows", rulerTable, kind)
	}
	return out
}

// slotBudget is the 07 §6 remaining affix/effect budget per slot (EPU).
var slotBudget = map[string]int{"weapon": 225, "robe": 180, "crown": 90, "bracer": 90, "boots": 90,
	"necklace": 81, "ring": 81, "pendant": 63}

type affixCount struct {
	id string
	n  int
}

// 23 §6 "标尺词条", (affix, count) per band and role group.
var rulerAffixSpec = map[string][]affixCount{
	"G2|OUTPUT_KITE": {{"aff_atk", 4}, {"aff_percent_pen", 3}, {"aff_crit", 1}, {"aff_hp", 4}},
	"G3|OUTPUT_KITE": {{"aff_atk", 4}, {"aff_percent_pen", 3}, {"aff_crit", 2}, {"aff_crit_dmg", 1},
		{"aff_atk_speed", 2}, {"aff_hp", 4}},
	"G2|TANK_HEAL": {{"aff_atk", 4}, {"aff_hp", 4}, {"aff_def", 4}},
	"G3|TANK_HEAL": {{"aff_atk", 4}, {"aff_percent_pen", 3}, {"aff_atk_speed", 1}, {"aff_hp", 4}, {"aff_def", 4}},
}

// place runs the DEC-2026-092 placement rule and returns slot -> affix list:
// units in spec order, each tried on slots from the largest remaining budget
// down (ties in item/slots order), depth first with backtracking when a later
// unit has no slot left (the attack-side units of G3 fill four slots exactly).
func place(t *testing.T, spec []affixCount, order []string, eligible map[string][]string, capPerSlot int) map[string][]string {
	t.Helper()
	var units []string
	for _, e := range spec {
		for range e.n {
			units = append(units, e.id)
		}
	}
	ranked := slices.Clone(order)
	sort.SliceStable(ranked, func(i, j int) bool { return slotBudget[ranked[i]] > slotBudget[ranked[j]] })
	got := map[string][]string{}
	var dfs func(i int) bool
	dfs = func(i int) bool {
		if i == len(units) {
			return true
		}
		id := units[i]
		for _, s := range ranked {
			if !slices.Contains(eligible[id], s) || len(got[s]) >= capPerSlot || slices.Contains(got[s], id) {
				continue
			}
			got[s] = append(got[s], id)
			if dfs(i + 1) {
				return true
			}
			got[s] = got[s][:len(got[s])-1]
		}
		return false
	}
	if !dfs(0) {
		t.Fatalf("no placement for %v", spec)
	}
	return got
}

func TestDEC092RulerAffix(t *testing.T) {
	var order []string
	for _, s := range table(t, "item/slots") {
		order = append(order, str(s["id"]))
	}
	eligible := map[string][]string{}
	for _, a := range table(t, "affix/affixes") {
		eligible[str(a["id"])] = strs(a["eligible_slots"])
	}
	caps := map[string]int{}
	for _, q := range table(t, "item/qualities") {
		caps[str(q["id"])] = int(ival(t, q["affix_count"]))
	}
	bandQuality := map[string]string{"G2": "bao", "G3": "xian"}
	bandTotal := map[string]int64{}
	for _, b := range table(t, "combat/builds/build_band") {
		bandTotal[str(b["band_id"])] = ival(t, b["min_qualified_affix_count"])
	}
	rows := rulerRows(t, "AFFIX")
	if len(rows) != len(rulerAffixSpec) {
		t.Fatalf("ruler affix rows = %d, want %d (G2, G3 x two role groups)", len(rows), len(rulerAffixSpec))
	}
	for _, r := range rows {
		band, group := str(r["band_id"]), str(r["role_group"])
		spec, ok := rulerAffixSpec[band+"|"+group]
		if !ok {
			t.Errorf("unexpected ruler affix row %s %s", band, group)
			continue
		}
		var total int64
		bySlot := map[string][]string{}
		for _, a := range list(r["affixes"]) {
			a := obj(a)
			total += ival(t, a["count"])
			slots := strs(a["slot_ids"])
			if int64(len(slots)) != ival(t, a["count"]) {
				t.Errorf("%s %s %s: %d slot_ids for count %d", band, group, str(a["affix_id"]), len(slots), ival(t, a["count"]))
			}
			for _, s := range slots {
				bySlot[s] = append(bySlot[s], str(a["affix_id"]))
			}
		}
		if total != bandTotal[band] {
			t.Errorf("%s %s affix total = %d, want %d (23 §3)", band, group, total, bandTotal[band])
		}
		want := place(t, spec, order, eligible, caps[bandQuality[band]])
		for _, s := range order {
			a, b := slices.Clone(bySlot[s]), slices.Clone(want[s])
			sort.Strings(a)
			sort.Strings(b)
			if !slices.Equal(a, b) {
				t.Errorf("%s %s slot %s affixes = %v, want %v", band, group, s, a, b)
			}
		}
	}
}

func TestDEC092RulerSetPieces(t *testing.T) {
	sets := byKey(t, table(t, "set/sets"), "id")
	four := []string{"weapon", "crown", "bracer", "necklace"}
	six := append(slices.Clone(four), "robe", "boots")
	gd := []string{"robe", "boots", "pendant"}
	rows := rulerRows(t, "SET_PIECES")
	if len(rows) != 16 {
		t.Fatalf("set piece rows = %d, want 16 (eight manuals x G2, G3)", len(rows))
	}
	class := map[string]string{"qmj_sha": "set_qm", "qmj_qing": "set_qm", "zyw_jin": "set_zy", "zyw_xue": "set_zy",
		"bcd_du": "set_bc", "bcd_hui": "set_bc", "wly_qi": "set_wl", "wly_feng": "set_wl"}
	group := map[string]string{"qmj_sha": "OUTPUT_KITE", "qmj_qing": "OUTPUT_KITE", "wly_qi": "OUTPUT_KITE",
		"wly_feng": "OUTPUT_KITE", "zyw_jin": "TANK_HEAL", "zyw_xue": "TANK_HEAL", "bcd_du": "TANK_HEAL", "bcd_hui": "TANK_HEAL"}
	type piece struct {
		set   string
		slots []string
	}
	for _, r := range rows {
		m, band := str(r["manual_id"]), str(r["band_id"])
		set := class[m]
		if set == "" {
			t.Errorf("unknown manual %s", m)
			continue
		}
		if str(r["role_group"]) != group[m] {
			t.Errorf("%s role_group = %s, want %s", m, str(r["role_group"]), group[m])
		}
		var want []piece
		switch {
		case band == "G2":
			want = []piece{{set, four}}
		case m == "zyw_xue" || m == "wly_feng":
			want = []piece{{set, four}, {"set_gd", gd}}
		default:
			want = []piece{{set, six}}
		}
		got := list(r["sets"])
		if len(got) != len(want) {
			t.Errorf("%s %s: %d sets, want %d", m, band, len(got), len(want))
			continue
		}
		for i, w := range want {
			g := obj(got[i])
			if str(g["set_id"]) != w.set || !slices.Equal(strs(g["slot_ids"]), w.slots) {
				t.Errorf("%s %s set %d = %v %v, want %v %v", m, band, i, g["set_id"], g["slot_ids"], w.set, w.slots)
			}
			for _, s := range strs(g["slot_ids"]) {
				if !slices.Contains(strs(sets[str(g["set_id"])]["member_slot_ids"]), s) {
					t.Errorf("%s %s: slot %s is not a member slot of %v", m, band, s, g["set_id"])
				}
			}
		}
	}
}

func TestDEC092RulerSoul(t *testing.T) {
	order := map[string]int{"fan": 1, "ling": 2, "bao": 3, "xian": 4, "shen": 5}
	want := map[string]struct {
		natal string
		slots []string
	}{
		"G1": {"bao", []string{"ling"}},
		"G2": {"bao", []string{"bao", "ling"}},
		"G3": {"bao", []string{"xian", "bao"}},
	}
	rows := byKey(t, rulerRows(t, "SOUL"), "band_id")
	if len(rows) != len(want) {
		t.Fatalf("soul rows = %d, want 3", len(rows))
	}
	bands := byKey(t, table(t, "combat/builds/build_band"), "band_id")
	for band, w := range want {
		r := rows[band]
		if str(r["natal_quality_id"]) != w.natal || !slices.Equal(strs(r["build_slot_quality_ids"]), w.slots) {
			t.Errorf("%s soul = natal %v slots %v, want natal %s slots %v", band, r["natal_quality_id"], r["build_slot_quality_ids"], w.natal, w.slots)
		}
		// 08 §6: median of 0.90-1.10.
		if ival(t, r["aptitude_bps"]) != 10000 {
			t.Errorf("%s aptitude_bps = %v, want 10000", band, r["aptitude_bps"])
		}
		// 08 §10: the natal soul tops out at bao.
		if order[str(r["natal_quality_id"])] > order["bao"] {
			t.Errorf("%s natal above bao", band)
		}
		// 23 §3 minima against the band row.
		req := obj(bands[band]["soul_requirement"])
		all := append([]string{str(r["natal_quality_id"])}, strs(r["build_slot_quality_ids"])...)
		if int64(len(all)) != ival(t, req["min_equipped_count"]) {
			t.Errorf("%s equips %d souls, want %d", band, len(all), ival(t, req["min_equipped_count"]))
		}
		for _, mq := range list(req["min_quality_souls"]) {
			mq := obj(mq)
			n := 0
			for _, q := range all {
				if order[q] >= order[str(mq["quality_id"])] {
					n++
				}
			}
			if int64(n) < ival(t, mq["min_count"]) {
				t.Errorf("%s has %d souls >= %v, want %d", band, n, mq["quality_id"], ival(t, mq["min_count"]))
			}
		}
		if wq := obj(req["wild_quality_required"]); wq != nil {
			if !slices.Contains(all[1:], str(wq["quality_id"])) {
				t.Errorf("%s lacks a wild %v soul in a build slot", band, wq["quality_id"])
			}
		}
	}
}

// The G3 output and kiting placement (DEC-2026-092 补充) is pinned: the
// depth-first rule with backtracking gives the same slots on every run, and
// the data carries exactly that assignment.
func TestDEC092G3OutputKitePlacementPinned(t *testing.T) {
	var order []string
	for _, s := range table(t, "item/slots") {
		order = append(order, str(s["id"]))
	}
	eligible := map[string][]string{}
	for _, a := range table(t, "affix/affixes") {
		eligible[str(a["id"])] = strs(a["eligible_slots"])
	}
	want := map[string][]string{
		"weapon":   {"aff_atk", "aff_percent_pen", "aff_atk_speed"},
		"bracer":   {"aff_atk", "aff_crit", "aff_atk_speed"},
		"necklace": {"aff_atk", "aff_percent_pen", "aff_crit"},
		"ring":     {"aff_atk", "aff_percent_pen", "aff_crit_dmg"},
		"robe":     {"aff_hp"}, "crown": {"aff_hp"}, "boots": {"aff_hp"}, "pendant": {"aff_hp"},
	}
	spec := rulerAffixSpec["G3|OUTPUT_KITE"]
	first := place(t, spec, order, eligible, 3)
	for range 3 {
		again := place(t, spec, order, eligible, 3)
		for _, s := range order {
			if !slices.Equal(first[s], again[s]) {
				t.Fatalf("placement not reproducible on %s: %v vs %v", s, first[s], again[s])
			}
		}
	}
	data := map[string][]string{}
	for _, r := range rulerRows(t, "AFFIX") {
		if str(r["band_id"]) != "G3" || str(r["role_group"]) != "OUTPUT_KITE" {
			continue
		}
		for _, a := range list(r["affixes"]) {
			a := obj(a)
			for _, s := range strs(a["slot_ids"]) {
				data[s] = append(data[s], str(a["affix_id"]))
			}
		}
	}
	for _, s := range order {
		for name, got := range map[string][]string{"placement": first[s], "data": data[s]} {
			g, w := slices.Clone(got), slices.Clone(want[s])
			sort.Strings(g)
			sort.Strings(w)
			if !slices.Equal(g, w) {
				t.Errorf("G3 OUTPUT_KITE %s on %s = %v, want %v", name, s, got, want[s])
			}
		}
	}
}
