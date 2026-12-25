package loot

import (
	"errors"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Boss shared pool (P2-A12b; 10 §7, §9; 11 §4 "组队共享资源按贡献资格切分同一总池";
// ISS-339 provisional): a fixed total is split equally among the
// qualified, the remainder one unit each to the highest contributions.
func TestSplitShared(t *testing.T) {
	cases := []struct {
		total   int64
		weights []num.BPS
		want    []int64
	}{
		{121, []num.BPS{5000, 3000, 2000}, []int64{41, 40, 40}},
		{121, []num.BPS{3000, 5000, 2000}, []int64{40, 41, 40}},
		{2, []num.BPS{1000, 6000, 3000}, []int64{0, 1, 1}},
		{5, []num.BPS{5000, 5000}, []int64{3, 2}}, // tie: the lower index
		{400, []num.BPS{10000}, []int64{400}},
		{0, []num.BPS{6000, 4000}, []int64{0, 0}},
	}
	for _, c := range cases {
		got, err := SplitShared(c.total, c.weights)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("SplitShared(%d, %v) = %v, want %v", c.total, c.weights, got, c.want)
		}
	}
	if _, err := SplitShared(10, nil); !errors.Is(err, ErrShared) {
		t.Errorf("no sharer: err = %v", err)
	}
	if _, err := SplitShared(-1, []num.BPS{1}); !errors.Is(err, ErrShared) {
		t.Errorf("negative total: err = %v", err)
	}
}

// The sum of the parts is always the total: nothing is created or lost.
func TestSplitSharedKeepsTotal(t *testing.T) {
	for n := 1; n <= 30; n++ {
		w := make([]num.BPS, n)
		for i := range w {
			w[i] = num.BPS((i*37)%101 + 1)
		}
		for total := int64(0); total <= 200; total += 7 {
			got, err := SplitShared(total, w)
			if err != nil {
				t.Fatal(err)
			}
			var sum int64
			for _, v := range got {
				sum += v
			}
			if sum != total {
				t.Fatalf("n %d total %d: parts %v sum %d", n, total, got, sum)
			}
		}
	}
}

// The recipient of a shared drop is drawn on RNG_LOOT weighted by the
// contribution (14 §12 "稀有共享池按贡献抽取有限实例"); a zero contribution
// (a key mechanic mark alone) still weighs 1. The same seed gives the same
// recipient; the frequencies follow the weights.
func TestPickRecipient(t *testing.T) {
	s := contract.PlatformStreams{}
	w := []num.BPS{7500, 2500}
	hits := [2]int{}
	const n = 20000
	for death := uint64(1); death <= n; death++ {
		i, step, err := PickRecipient(s, death, 1008, w)
		if err != nil {
			t.Fatal(err)
		}
		j, again, _ := PickRecipient(s, death, 1008, w)
		if i != j || step != again || step.Step != StepRecipient || step.Value != uint64(i) {
			t.Fatalf("death %d: pick %d/%d step %+v %+v", death, i, j, step, again)
		}
		hits[i]++
	}
	if got := float64(hits[0]) / n; got < 0.74 || got > 0.76 {
		t.Fatalf("75%% contributor picked %.4f", got)
	}
	zero := 0
	for death := uint64(1); death <= 5000; death++ {
		i, _, err := PickRecipient(s, death, 200_000+SeqMaterialRecipientOffset, []num.BPS{0, 0})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			zero++
		}
	}
	if zero == 0 || zero == 5000 {
		t.Fatalf("zero weights: first picked %d of 5000", zero)
	}
	if _, _, err := PickRecipient(s, 1, 1008, nil); !errors.Is(err, ErrShared) {
		t.Fatalf("no sharer: err = %v", err)
	}
}

// The recipient seeds live inside their asset type's range and never
// collide with a draw: equipment draw k's recipient is a step of the draw;
// the merged material stack's is past every material draw.
func TestRecipientSeqs(t *testing.T) {
	if SeqRecipientStep <= stepUniquePick || SeqRecipientStep >= seqStride {
		t.Fatalf("recipient step %d", SeqRecipientStep)
	}
	if SeqMaterialRecipient != seqMaterial+SeqMaterialRecipientOffset || SeqMaterialRecipient >= seqStone {
		t.Fatalf("material recipient seq %d", SeqMaterialRecipient)
	}
}
