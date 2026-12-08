package instance

import (
	"errors"
	"slices"
	"testing"
)

// P2-B05 锁定与解锁：改锁定状态、版本加一、各写一条 LOCKED/UNLOCKED 账本；
// 已是该状态时什么都不写；终态实例不能改。
func TestSetLocked(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(40, 3, 0), nil)
	got, err := SetLocked(ctx, m, memOp("cmd:l1"), 40, 0, true)
	if err != nil || !got.Locked || got.Version != 1 || !m.items[40].Locked {
		t.Fatalf("lock %+v %v", got, err)
	}
	if got, err = SetLocked(ctx, m, memOp("cmd:l2"), 40, 1, true); err != nil || got.Version != 1 {
		t.Fatalf("lock again %+v %v", got, err)
	}
	if got, err = SetLocked(ctx, m, memOp("cmd:u1"), 40, 1, false); err != nil || got.Locked || got.Version != 2 {
		t.Fatalf("unlock %+v %v", got, err)
	}
	types := []string{}
	for _, r := range m.ledger {
		types = append(types, r.Type)
	}
	if !slices.Equal(types, []string{"CREATED", "LOCKED", "UNLOCKED"}) {
		t.Errorf("ledger types %v", types)
	}
	if r := m.ledger[1]; r.AmountBefore != 3 || r.AmountAfter != 3 || r.From == nil || r.To.Location != LocBag {
		t.Errorf("lock ledger row %+v", r)
	}
	if _, err := SetLocked(ctx, m, memOp("cmd:l3"), 40, 0, true); err == nil {
		t.Error("stale version accepted")
	}
	if _, err := Destroy(ctx, m, memOp("cmd:d"), 40, 2, LocDestroyed); err != nil {
		t.Fatal(err)
	}
	if _, err := SetLocked(ctx, m, memOp("cmd:l4"), 40, 3, true); !errors.Is(err, ErrTerminal) {
		t.Errorf("lock a destroyed stack: %v", err)
	}
}

// 部分消耗与丢弃：数量减少、原位不动、写一条 CONSUMED/DESTROYED 账本（前后数量）；
// 数量等于全部时实例进入终态；数量越界被拒。
func TestReduce(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(50, 5, 0), nil)
	got, err := Reduce(ctx, m, memOp("cmd:use1"), 50, 0, 2, LocConsumed)
	if err != nil || got.Amount != 3 || got.Place.Location != LocBag || got.Version != 1 {
		t.Fatalf("partial use %+v %v", got, err)
	}
	if r := m.ledger[1]; r.Type != "CONSUMED" || r.AmountBefore != 5 || r.AmountAfter != 3 || r.To.Location != LocBag {
		t.Errorf("partial use ledger %+v", r)
	}
	for _, n := range []int64{0, -1, 4} {
		if _, err := Reduce(ctx, m, memOp("cmd:bad"), 50, 1, n, LocDestroyed); !errors.Is(err, ErrSplitAmount) {
			t.Errorf("reduce %d: %v", n, err)
		}
	}
	if got, err = Reduce(ctx, m, memOp("cmd:drop"), 50, 1, 3, LocDestroyed); err != nil || got.Place.Location != LocDestroyed {
		t.Fatalf("discard the rest %+v %v", got, err)
	}
	if r := m.ledger[len(m.ledger)-1]; r.Type != "DESTROYED" || r.AmountBefore != 3 || r.AmountAfter != 0 {
		t.Errorf("discard ledger %+v", r)
	}
	if _, err := Reduce(ctx, m, memOp("cmd:x"), 50, 2, 1, LocBag); !errors.Is(err, ErrBadInput) {
		t.Errorf("reduce into the bag: %v", err)
	}
}
