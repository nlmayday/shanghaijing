package formal

import "testing"

// DEC-2026-097 (10 §10.1, §10.3; 21 §6; 23 §3): the elite-and-above set
// replacement rate goes from 10% to 30%; G2 needs at least 1 real set piece
// (was 2), G3 keeps 4.

// Every set source row, cave-boss rows included ("same as the elite of the
// realm"), resolves its set rate to 30% and its unique rate to 5%.
func TestDEC097SetReplaceRate(t *testing.T) {
	rows := table(t, "set/sources")
	if len(rows) == 0 {
		t.Fatal("set/sources is empty")
	}
	for _, r := range rows {
		if got := paramNum(t, r["set_replace_rate_bps_ref"]); got != 3000 {
			t.Errorf("%s: set replace rate %d bps, want 3000 (DEC-2026-097)", str(r["id"]), got)
		}
		if got := paramNum(t, r["unique_replace_rate_bps_ref"]); got != 500 {
			t.Errorf("%s: unique replace rate %d bps, want 500", str(r["id"]), got)
		}
	}
}

func TestDEC097TrueSetPieces(t *testing.T) {
	bands := map[string]map[string]any{}
	for _, b := range table(t, "combat/builds/build_band") {
		bands[str(b["band_id"])] = b
	}
	for b, want := range map[string]int64{"G2": 1, "G3": 4} {
		if v := bands[b]["min_true_set_pieces"]; v == nil || ival(t, v) != want {
			t.Errorf("%s min_true_set_pieces %v, want %d (DEC-2026-097)", b, v, want)
		}
	}
}
