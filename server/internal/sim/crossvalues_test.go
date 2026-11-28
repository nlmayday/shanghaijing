package sim

import "testing"

// P0-D13 / P0-G09: the configuration side of the cross-check, computed
// through the formula library from the formal data/config.
func TestCrossValuesFormal(t *testing.T) {
	rep, err := CrossValues(formalBundle(t))
	if err != nil {
		t.Fatal(err)
	}
	s := rep.Sections[0]
	want := map[string]string{
		"growth.node.1.attack":       "60",
		"growth.node.20.hp":          "32290",
		"enhance.node.20.materials":  "1147",  // BG-08
		"enhance.node.20.stone_base": "13764", // BG-08
		"craft.node.1.materials":     "21",
		"reforge.node.1.stone_base":  "1000",
		"quality.shen.q_fp":          "16500",
		"cycle.share.G1.node1":       "30.0",
		"cycle.share.G2.node12":      "22.9",
		"cycle.share.G3.node20":      "22.5",
	}
	for k, v := range want {
		if got := cell(t, s, k, "value"); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if len(s.Rows) != 210 {
		t.Errorf("%d keys, want 210", len(s.Rows))
	}
}
