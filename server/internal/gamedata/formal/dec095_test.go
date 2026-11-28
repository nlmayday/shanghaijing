package formal

import (
	"slices"
	"testing"
)

// DEC-2026-095 data batch (23 §3 G2/G3 rows; 21 §6 补充).

// G2: at least 2 real set pieces, no aptitude condition. G3: at least 4
// real set pieces, only loose key-slot pieces at 1.20, no other-slot floor.
func TestDEC095BandRows(t *testing.T) {
	bands := map[string]map[string]any{}
	for _, b := range table(t, "combat/builds/build_band") {
		bands[str(b["band_id"])] = b
	}
	g2, g3 := bands["G2"], bands["G3"]
	for _, k := range []string{"key_slot_min_aptitude_bps", "other_slot_min_aptitude_bps"} {
		if _, ok := g2[k]; ok {
			t.Errorf("G2 still has %s", k)
		}
	}
	if _, ok := g3["other_slot_min_aptitude_bps"]; ok {
		t.Error("G3 still has other_slot_min_aptitude_bps")
	}
	if g3["key_slot_min_aptitude_bps"] == nil || ival(t, g3["key_slot_min_aptitude_bps"]) != 12000 {
		t.Errorf("G3 key-slot floor %v, want 12000", g3["key_slot_min_aptitude_bps"])
	}
	for b, want := range map[string]int64{"G2": 2, "G3": 4} {
		if v := bands[b]["min_true_set_pieces"]; v == nil || ival(t, v) != want {
			t.Errorf("%s min_true_set_pieces %v, want %d", b, v, want)
		}
	}
}

// Cave bosses drop the set pool of the realm the cave sits in (夔雷古台,
// a 地级 cave at jindan nodes, drops the jindan pool). The rows sit on the
// prototypes m307 (jindan), m407 (yuanying), m507 (huashen) until the
// eight CAVE-BOSS-* are entered (ISS-108).
func TestDEC095CaveBossSetsByRealm(t *testing.T) {
	realm := map[string]string{}
	for _, m := range table(t, "monster/monster_templates") {
		if tags := strs(m["realm_tags"]); len(tags) == 1 {
			realm[str(m["monster_id"])] = tags[0]
		}
	}
	pool := map[string][]string{"jindan": jindanPool, "yuanying": yuanyingPool, "huashen": allSets}
	for _, m := range []string{"m307", "m407", "m507"} {
		got, _ := setsOf(t, m)
		if want := pool[realm[m]]; !slices.Equal(got, want) {
			t.Errorf("cave boss %s (realm %q) sets %v, want %v", m, realm[m], got, want)
		}
	}
	for _, r := range table(t, "set/sources") {
		for _, m := range strs(r["monster_ids"]) {
			if slices.Contains([]string{"m307", "m407", "m507"}, m) && str(r["realm_band"]) != realm[m] {
				t.Errorf("source %s realm_band %s, cave boss %s sits in %s", r["id"], r["realm_band"], m, realm[m])
			}
		}
	}
}

// The two 镇岳 tank manuals drop healing amplification from their
// qualified affixes.
func TestDEC095TankNoHealAmp(t *testing.T) {
	for _, r := range table(t, "combat/builds/qualified_affix_rule") {
		m := str(r["manual_id"])
		if (m == "zyw_jin" || m == "zyw_xue") && slices.Contains(strs(r["qualified_affix_ids"]), "aff_heal") {
			t.Errorf("%s still qualifies aff_heal", r["id"])
		}
	}
}
