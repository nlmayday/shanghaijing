package combat

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ISS-263④: one tick of a percentage potion (02_requirements/24 §3.1 回灵散
// 每秒 4% 最大 MP), with the potion bonus of 05 §10.2, floored (rounding not
// given by the design, ISS-263 note) and clipped to the missing amount.
func TestPotionTick(t *testing.T) {
	cases := []struct {
		name string
		in   PotionTickInput
		want int64
	}{
		{"4% of 1000", PotionTickInput{Max: 1000, Ratio: 400}, 40},
		{"floor 39.96", PotionTickInput{Max: 999, Ratio: 400}, 39},
		{"potion bonus 30%", PotionTickInput{Max: 1000, Ratio: 400, Bonus: 3000}, 52},
		{"bonus floors once at the end", PotionTickInput{Max: 333, Ratio: 400, Bonus: 2500}, 16}, // 333×0.04×1.25 = 16.65
		{"clipped to missing", PotionTickInput{Max: 1000, Current: 990, Ratio: 400}, 10},
		{"full", PotionTickInput{Max: 1000, Current: 1000, Ratio: 400}, 0},
		{"zero max", PotionTickInput{Max: 0, Ratio: 400}, 0},
	}
	for _, c := range cases {
		got, err := PotionTick(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// Five ticks of 4% restore 20% of max MP from empty (24 §3.1).
func TestPotionTicksSumToTheWholeDose(t *testing.T) {
	in := PotionTickInput{Max: 2500, Ratio: 400}
	for range 5 {
		g, err := PotionTick(in)
		if err != nil {
			t.Fatal(err)
		}
		in.Current += g
	}
	if in.Current != 500 {
		t.Errorf("five ticks restored %d, want 500", in.Current)
	}
}

func TestPotionTickRejectsBadInput(t *testing.T) {
	bad := []PotionTickInput{
		{Max: -1, Ratio: 400},
		{Max: 100, Current: -1, Ratio: 400},
		{Max: 100, Current: 101, Ratio: 400},
		{Max: 100, Ratio: -1},
		{Max: 100, Ratio: num.BPSScale + 1},
		{Max: 100, Ratio: 400, Bonus: -1},
	}
	for _, in := range bad {
		if _, err := PotionTick(in); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%+v: err %v, want ErrInvalidInput", in, err)
		}
	}
}
