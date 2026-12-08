package gmgrant

import (
	"math"
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Amounts above the slot limit become several piles; the first takes the
// requested slot, the rest are placed automatically; amounts are conserved.
func TestStackPilesSplitByLimit(t *testing.T) {
	piles, code := stackPiles("mat_a", 2500, 999, false, 4, 10)
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED || len(piles) != 3 {
		t.Fatalf("piles %v code %s", piles, code)
	}
	var sum int64
	for i, p := range piles {
		sum += p.amount
		want := autoSlot
		if i == 0 {
			want = 4
		}
		if p.slot != want || p.template != "mat_a" || p.amount > 999 {
			t.Errorf("pile %d = %+v", i, p)
		}
	}
	if sum != 2500 || piles[2].amount != 502 {
		t.Errorf("sum %d, last %d", sum, piles[2].amount)
	}
	if one, _ := stackPiles("pill", 99, 99, true, autoSlot, 10); len(one) != 1 || !one[0].bound || one[0].amount != 99 {
		t.Errorf("exact limit: %+v", one)
	}
}

// More piles than the bag could ever hold is BAG_FULL without building them.
func TestStackPilesTooManyIsBagFull(t *testing.T) {
	if piles, code := stackPiles("mat_a", math.MaxInt64, 1, false, autoSlot, 40); code != pb.ErrorCode_ERROR_CODE_BAG_FULL || piles != nil {
		t.Errorf("huge amount: %d piles, code %s", len(piles), code)
	}
}

func pieces(slots ...int) []piece {
	out := make([]piece, len(slots))
	for i, s := range slots {
		out[i] = piece{template: "x", amount: 1, slot: s}
	}
	return out
}

// Requested slots are honoured, the others fill the lowest free slots.
func TestAssignSlots(t *testing.T) {
	got, code := assignSlots(pieces(autoSlot, 5, autoSlot), 8, map[int]bool{0: true, 2: true})
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED || !slices.Equal(got, []int{1, 5, 3}) {
		t.Errorf("slots %v code %s, want [1 5 3]", got, code)
	}
}

// Occupied, out-of-range or doubled requested slots are BAG_SLOT_INVALID; not
// enough room for everything is BAG_FULL.
func TestAssignSlotsRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		ps       []piece
		capacity int
		occupied map[int]bool
		want     pb.ErrorCode
	}{
		"occupied":     {pieces(2), 8, map[int]bool{2: true}, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID},
		"out of range": {pieces(8), 8, nil, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID},
		"twice":        {pieces(3, 3), 8, nil, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID},
		"full":         {pieces(autoSlot, autoSlot, autoSlot), 4, map[int]bool{0: true, 1: true}, pb.ErrorCode_ERROR_CODE_BAG_FULL},
		"full with requested": {pieces(3, autoSlot, autoSlot), 4, map[int]bool{0: true, 1: true},
			pb.ErrorCode_ERROR_CODE_BAG_FULL},
	} {
		if got, code := assignSlots(c.ps, c.capacity, c.occupied); code != c.want || got != nil {
			t.Errorf("%s: slots %v code %s, want %s", name, got, code, c.want)
		}
	}
}
