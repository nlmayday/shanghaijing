package sim

import (
	"strconv"
	"testing"
)

// ISS-305①: the normal-tier kill-time regression (02_requirements/10 §2.1)
// covers every node of the starter weapon's realm × the three normal tiers
// × naked / starter weapon / G1 standard, for each class's first manual.
// With the starter weapon at the starter node every class kills each normal
// tier within its 10 §2.1 target band; the weapon never makes a kill slower.
func TestTTKStarterBands(t *testing.T) {
	e := formalCombat(t)
	r, err := TTK(e, CombatOptions{Seed: 1, Seeds: 20})
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "普通怪击杀时长")
	node, tier, load, class := col(t, s, "node"), col(t, s, "tier"), col(t, s, "loadout"), col(t, s, "class")
	p50, verdict := col(t, s, "ttk_p50_s"), col(t, s, "verdict")
	if len(s.Rows) != 4*3*3*4 {
		t.Fatalf("%d rows, want 144", len(s.Rows))
	}
	naked := map[string]float64{}
	for _, row := range s.Rows {
		v, err := strconv.ParseFloat(row[p50], 64)
		if err != nil {
			t.Fatalf("row %v: p50 %q", row, row[p50])
		}
		key := row[node] + row[tier] + row[class]
		switch row[load] {
		case loadNaked:
			naked[key] = v
		case loadStarter:
			if row[node] == "1" && row[verdict] != "PASS" {
				t.Errorf("starter weapon node 1 %s %s: %ss (%s)", row[class], row[tier], row[p50], row[verdict])
			}
			if n, ok := naked[key]; ok && v > n {
				t.Errorf("%s: starter weapon %ss slower than naked %ss", key, row[p50], strconv.FormatFloat(n, 'f', 2, 64))
			}
		}
	}
}
