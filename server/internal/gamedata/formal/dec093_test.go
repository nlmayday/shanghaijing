package formal

import (
	"slices"
	"sort"
	"testing"
)

// DEC-2026-093 data batch (23 §3; 21 §6 补充; 10 §10.2 洞天首领套装替换段).

// setsOf unions the set pools of every set/sources row naming the monster,
// and returns the set-rate references those rows use.
func setsOf(t *testing.T, monster string) ([]string, []string) {
	t.Helper()
	var sets, refs []string
	for _, r := range table(t, "set/sources") {
		if slices.Contains(strs(r["monster_ids"]), monster) {
			sets = append(sets, strs(r["set_ids"])...)
			refs = append(refs, str(r["set_replace_rate_bps_ref"]))
		}
	}
	sort.Strings(sets)
	return slices.Compact(sets), slices.Compact(refs)
}

var (
	// dec093Jindan are the A-line fixture sources whose pool DEC-2026-093
	// widens (21 §6 补充).
	dec093Jindan = map[string]bool{"M304": true, "M305": true, "M308": true}
	jindanPool   = []string{"set_bc", "set_qm", "set_rm", "set_tr", "set_wl", "set_zy"}
	yuanyingPool = []string{"set_gd", "set_rm", "set_wl", "set_zy"}
	allSets      = []string{"set_bc", "set_gd", "set_qm", "set_rm", "set_tr", "set_wl", "set_zy"}
)

// The jindan pool adds 镇岳 and 万灵 to 青冥 and 百草 under the same
// conditions: every jindan elite and region boss can drop all four sect sets.
func TestDEC093JindanSectSets(t *testing.T) {
	for _, m := range []string{"m304", "m305", "m308"} {
		got, _ := setsOf(t, m)
		if !slices.Equal(got, jindanPool) {
			t.Errorf("%s sets %v, want %v", m, got, jindanPool)
		}
	}
}

// Cave bosses get set source rows by the realm the cave sits in (DEC-2026-095;
// formal TestDEC095CaveBossSetsByRealm), at the elite replacement rate. CAVE-BOSS-* are not in
// monster_templates yet (ISS-108 ⑥), so the rows sit on the rank CAVE_BOSS
// prototypes m307 (赤炎, 玄), m407 (赤炎深境, 地) and m507 (昆仑, 天).
func TestDEC093CaveBossSets(t *testing.T) {
	_, eliteRefs := setsOf(t, "m304")
	want := map[string][]string{"m307": jindanPool, "m407": yuanyingPool, "m507": allSets}
	for m, w := range want {
		got, refs := setsOf(t, m)
		if !slices.Equal(got, w) {
			t.Errorf("cave boss %s sets %v, want %v", m, got, w)
		}
		if !slices.Equal(refs, eliteRefs) {
			t.Errorf("cave boss %s set rate %v, elite %v", m, refs, eliteRefs)
		}
	}
}

// The seven draft qualified-affix manuals turn active after the band
// reverse check (DEC-2026-083): every ruler affix (ruler_loadout AFFIX rows,
// by the manual's role group) sits on a slot where it qualifies for the
// manual, so each ruler reaches its band's min_qualified_affix_count; and
// each manual keeps at least 85% of the legal families (23 §3 G1 row).
func TestDEC093QualifiedReverseCheck(t *testing.T) {
	qual := map[[2]string][]string{}
	for _, r := range table(t, "combat/builds/qualified_affix_rule") {
		if s := str(r["status"]); s != "" && s != "active" {
			t.Errorf("qualified rule %s is %s", r["id"], s)
		}
		qual[[2]string{str(r["manual_id"]), str(r["slot_id"])}] = strs(r["qualified_affix_ids"])
	}
	legal, need := 0, map[string]int64{}
	for _, a := range table(t, "affix/affixes") {
		legal += len(strs(a["eligible_slots"]))
	}
	for _, b := range table(t, "combat/builds/build_band") {
		need[str(b["band_id"])] = ival(t, b["min_qualified_affix_count"])
	}
	group, place := map[string]string{}, map[[2]string][]any{}
	for _, r := range table(t, rulerTable) {
		switch str(r["kind"]) {
		case "SET_PIECES":
			group[str(r["manual_id"])] = str(r["role_group"])
		case "AFFIX":
			place[[2]string{str(r["band_id"]), str(r["role_group"])}] = list(r["affixes"])
		}
	}
	perManual := map[string]int{}
	for k, ids := range qual {
		perManual[k[0]] += len(ids)
	}
	if len(perManual) != 8 {
		t.Fatalf("qualified rules cover %d manuals, want 8", len(perManual))
	}
	for m, n := range perManual {
		if n*100 < legal*85 {
			t.Errorf("%s keeps %d of %d legal families, below 85%%", m, n, legal)
		}
		for _, b := range []string{"G2", "G3"} {
			got := 0
			for _, raw := range place[[2]string{b, group[m]}] {
				e := obj(raw)
				for _, s := range strs(e["slot_ids"]) {
					if slices.Contains(qual[[2]string{m, s}], str(e["affix_id"])) {
						got++
					} else {
						t.Errorf("%s %s ruler affix %s on %s is not qualified", m, b, e["affix_id"], s)
					}
				}
			}
			if int64(got) < need[b] {
				t.Errorf("%s %s ruler has %d qualified affixes, band needs %d", m, b, got, need[b])
			}
		}
	}
}
