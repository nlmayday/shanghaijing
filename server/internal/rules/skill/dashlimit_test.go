package skill

import "testing"

// DashLimit (05 §10.3; DEC-2026-140②): displacement_m within the single
// limit, the finisher limit for an authorised long displacement, and the
// limit itself when the skill gives no distance. The world runtime and the
// timeline kernel both read this one function.
func TestDashLimit(t *testing.T) {
	p := Params{MaxDisplacement: 6000, FinisherDisplacement: 8000}
	cases := []struct {
		name string
		c    Contract
		want int64
	}{
		{"御剑突进 6 m", Contract{Displacement: 6000}, 6000},
		{"shorter than the limit", Contract{Displacement: 4500}, 4500},
		{"above the single limit", Contract{Displacement: 7000}, 6000},
		{"no distance: the limit", Contract{}, 6000},
		{"long finisher", Contract{Displacement: 7500, LongDisplacement: true}, 7500},
		{"long finisher without distance", Contract{LongDisplacement: true}, 8000},
	}
	for _, c := range cases {
		if got := DashLimit(p, c.c); int64(got) != c.want {
			t.Errorf("%s: DashLimit %d, want %d", c.name, got, c.want)
		}
	}
	if got := DashLimit(Params{}, Contract{Displacement: 3000}); got != 3000 {
		t.Errorf("no limit configured: DashLimit %d, want the skill's 3000", got)
	}
}
