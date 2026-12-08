package instance

import (
	"errors"
	"testing"
)

// P2-B05 整理与交换（15 §6.2）：一次改多个格位，先让出到容量之外再落位；只给换了格的实例写
// MOVED 账本与事件；目标格越界、重复、被别的实例占着、版本过期、终态与不在该容器都被拒且不改任何东西。
func TestRearrange(t *testing.T) {
	m := newMemStore()
	for i, slot := range []int{0, 1, 2} {
		mustCreate(t, m, memStack(int64(60+i), 1, slot), nil)
	}
	op := memOp("cmd:sort")
	got, err := Rearrange(ctx, m, op, 1, map[int64]int{60: 1, 61: 0, 62: 2}, map[int64]int64{60: 0})
	if err != nil || len(got) != 2 {
		t.Fatalf("swap %+v %v", got, err)
	}
	if m.items[60].Place.Slot != 1 || m.items[61].Place.Slot != 0 || m.items[62].Place.Slot != 2 {
		t.Errorf("slots after swap: %d %d %d", m.items[60].Place.Slot, m.items[61].Place.Slot, m.items[62].Place.Slot)
	}
	if m.items[60].Version != 2 || m.items[62].Version != 0 {
		t.Errorf("versions %d %d, want 2 (parked then placed) and 0 (unchanged)", m.items[60].Version, m.items[62].Version)
	}
	if n := len(m.ledger); n != 5 || m.ledger[3].Type != "MOVED" || m.ledger[4].Type != "MOVED" {
		t.Errorf("ledger %d rows %+v", n, m.ledger)
	}
	if len(op.Events()) != 2 {
		t.Errorf("events %d, want 2", len(op.Events()))
	}
}

func TestRearrangeRefusals(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(60, 1, 0), nil)
	mustCreate(t, m, memStack(61, 1, 1), nil)
	inWH := mustCreate(t, m, memStack(62, 1, 2), nil)
	inWH.Place = InSlot(LocCharWarehouse, 2, "CHAR_WAREHOUSE", 0, 7)
	m.items[62] = inWH // placed in the warehouse directly; creation only lands in the bag
	cases := []struct {
		name     string
		moves    map[int64]int
		expected map[int64]int64
		want     error
	}{
		{"past capacity", map[int64]int{60: 30}, nil, ErrSlotInvalid},
		{"negative", map[int64]int{60: -1}, nil, ErrSlotInvalid},
		{"same slot twice", map[int64]int{60: 5, 61: 5}, nil, ErrSlotInvalid},
		{"occupied", map[int64]int{60: 1}, nil, ErrSlotInvalid},
		{"other container", map[int64]int{62: 3}, nil, ErrSlotInvalid},
		{"missing item", map[int64]int{99: 3}, nil, ErrNotFound},
	}
	for _, c := range cases {
		if _, err := Rearrange(ctx, m, memOp("cmd:"+c.name), 1, c.moves, c.expected); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	var ve *VersionError
	if _, err := Rearrange(ctx, m, memOp("cmd:stale"), 1, map[int64]int{60: 4}, map[int64]int64{60: 3}); !errors.As(err, &ve) {
		t.Errorf("stale version: %v", err)
	}
	if m.items[60].Place.Slot != 0 || m.items[61].Place.Slot != 1 || len(m.ledger) != 3 {
		t.Error("a refused rearrangement changed something")
	}
	if _, err := Rearrange(ctx, m, &Op{}, 1, map[int64]int{60: 4}, nil); err == nil {
		t.Error("an invalid op was accepted")
	}
	if _, err := Destroy(ctx, m, memOp("cmd:d"), 61, 0, LocDestroyed); err != nil {
		t.Fatal(err)
	}
	if _, err := Rearrange(ctx, m, memOp("cmd:term"), 1, map[int64]int{61: 4}, nil); !errors.Is(err, ErrTerminal) {
		t.Errorf("terminal: %v", err)
	}
	delete(m.containers, 1)
	if _, err := Rearrange(ctx, m, memOp("cmd:nocont"), 1, map[int64]int{60: 4}, nil); !errors.Is(err, ErrSlotInvalid) {
		t.Errorf("missing container: %v", err)
	}
}

// Store failures surface as errors and leave the instance in place.
func TestRearrangeStoreFailures(t *testing.T) {
	for _, method := range []string{"Lock", "Containers", "SlotTaken", "Update", "Ledger"} {
		m := newMemStore()
		mustCreate(t, m, memStack(60, 1, 0), nil)
		m.fail = method
		if _, err := Rearrange(ctx, m, memOp("cmd:f"), 1, map[int64]int{60: 4}, nil); !errors.Is(err, errInjected) {
			t.Errorf("%s failure: %v", method, err)
		}
	}
}
