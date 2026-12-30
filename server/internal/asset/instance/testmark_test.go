package instance

import (
	"errors"
	"testing"
)

// ISS-407 (总指挥 2026-12-31): an instance entering a test account's
// holding is test-marked at the kernel's one entry — Create, and any
// owner change (Move, Split, Merge from the ground, MergeIn of new pieces).
// The mark only ever goes on; nothing clears it.

// testBag is a slot of character 8's bag (account 80).
func testBag(slot int) Place { return InSlot(LocBag, 5, "BAG", slot, 8) }

func markedStore() *memStore {
	m := newMemStore()
	m.tests[80] = true
	return m
}

func TestCreateForTestOwnerIsMarked(t *testing.T) {
	m := markedStore()
	it := memStack(100, 2, 0)
	it.Place = testBag(0)
	got := mustCreate(t, m, it, nil)
	if !got.TestMarked() || !m.items[100].TestMark {
		t.Errorf("created for a test account: mark %v stored %v", got.TestMarked(), m.items[100].TestMark)
	}
	plain := mustCreate(t, m, memStack(101, 2, 0), nil)
	if plain.TestMarked() || m.items[101].TestMark {
		t.Error("created for a regular account is marked")
	}
	ground := memStack(102, 2, 0)
	ground.Place = AtRef(LocGround, 900, 0)
	if g := mustCreate(t, m, ground, nil); g.TestMarked() {
		t.Error("ownerless ground instance is marked")
	}
}

func TestCreateMarkedEventsCarryMark(t *testing.T) {
	m := markedStore()
	it := memStack(103, 1, 1)
	it.Place = testBag(1)
	op := memOp("drop:d1")
	if _, err := Create(ctx, m, op, it, nil); err != nil {
		t.Fatal(err)
	}
	if ev := op.Events(); len(ev) != 1 || !ev[0].TestMarked {
		t.Errorf("created event of a test-owned instance %+v", ev)
	}
}

func TestMoveFromGroundToTestOwnerMarks(t *testing.T) {
	m := markedStore()
	for i, id := range []int64{110, 111} {
		g := memStack(id, 1, 0)
		g.Place = AtRef(LocGround, int64(910+i), 0)
		mustCreate(t, m, g, nil)
	}
	got, err := Move(ctx, m, memOp("cmd:pick-test"), 110, 0, testBag(0))
	if err != nil || !got.TestMarked() || !m.items[110].TestMark {
		t.Fatalf("pickup by a test account %+v %v", got, err)
	}
	got, err = Move(ctx, m, memOp("cmd:pick-plain"), 111, 0, bag(0))
	if err != nil || got.TestMarked() || m.items[111].TestMark {
		t.Fatalf("pickup by a regular account %+v %v", got, err)
	}
}

func TestOwnerTestReadOncePerOwnerChange(t *testing.T) {
	m := markedStore()
	mustCreate(t, m, memStack(115, 1, 0), nil)
	reads := m.testReads
	if _, err := Move(ctx, m, memOp("cmd:inbag"), 115, 0, bag(3)); err != nil {
		t.Fatal(err)
	}
	if m.testReads != reads {
		t.Errorf("a move inside the same holding read the test mark (%d reads)", m.testReads-reads)
	}
}

func TestOwnerTestReadFailureAborts(t *testing.T) {
	m := markedStore()
	m.fail = "OwnerIsTest"
	it := memStack(116, 1, 0)
	if _, err := Create(ctx, m, memOp("drop:d1"), it, nil); !errors.Is(err, errInjected) {
		t.Errorf("create with a failing test read: %v", err)
	}
}

func TestMarkSurvivesMoveSplitMerge(t *testing.T) {
	m := newMemStore()
	it := memStack(120, 6, 0)
	it.TestMark = true
	mustCreate(t, m, it, nil)
	moved, err := Move(ctx, m, memOp("cmd:acct"), 120, 0, InAccountWarehouse(4, 0, 70))
	if err != nil || !moved.TestMarked() || !m.items[120].TestMark {
		t.Fatalf("move to the account warehouse %+v %v", moved, err)
	}
	src, child, err := Split(ctx, m, memOp("cmd:split"), 120, 1, 2, 121, bag(1))
	if err != nil || !src.TestMarked() || !child.TestMarked() || !m.items[121].TestMark {
		t.Fatalf("split %+v %+v %v", src, child, err)
	}
	if _, _, err := Split(ctx, m, memOp("cmd:split2"), 121, 0, 1, 122, bag(2)); err != nil || !m.items[122].TestMark {
		t.Fatalf("split in the bag %+v %v", m.items[122], err)
	}
	s, d, err := Merge(ctx, m, memOp("cmd:merge"), 122, 0, 121, 1, 1, 99)
	if err != nil || !d.TestMarked() || !m.items[121].TestMark || !m.items[122].TestMark {
		t.Fatalf("merge %+v %+v %v", s, d, err)
	}
}

func TestMarkedAndUnmarkedDoNotStack(t *testing.T) {
	a, b := memStack(130, 1, 0), memStack(131, 1, 1)
	b.TestMark = true
	if err := CanStack(a, b); !errors.Is(err, ErrStackMismatch) {
		t.Errorf("unmarked with marked: %v", err)
	}
	if err := CanStack(b, a); !errors.Is(err, ErrStackMismatch) {
		t.Errorf("marked with unmarked: %v", err)
	}
	m := newMemStore()
	mustCreate(t, m, a, nil)
	mustCreate(t, m, b, nil)
	if _, _, err := Merge(ctx, m, memOp("cmd:m"), 131, 0, 130, 0, 1, 99); !errors.Is(err, ErrStackMismatch) {
		t.Errorf("merge marked into unmarked: %v", err)
	}
	if m.items[130].Amount != 1 || m.items[130].TestMark {
		t.Errorf("unmarked stack changed %+v", m.items[130])
	}
}

// A test account picking an ownerless ground stack into its own marked
// stack merges: the pieces become test-owned, so marked.
func TestGroundMergeIntoTestOwnerStack(t *testing.T) {
	m := markedStore()
	own := memStack(140, 2, 0)
	own.Place = testBag(0)
	mustCreate(t, m, own, nil)
	g := memStack(141, 3, 0)
	g.Place = AtRef(LocGround, 940, 0)
	mustCreate(t, m, g, nil)
	_, d, err := Merge(ctx, m, memOp("cmd:pick"), 141, 0, 140, 0, 3, 99)
	if err != nil || d.Amount != 5 || !m.items[140].TestMark {
		t.Fatalf("ground merge into a test stack %+v %v", d, err)
	}
	if !m.items[141].TestMark {
		t.Error("the consumed ground stack's pieces entered a test holding unmarked")
	}
}

// New pieces merged into a test account's stack mark it (a legacy stack
// from before the backfill gets the mark on its next change).
func TestMergeInMarksTestOwnerStack(t *testing.T) {
	m := markedStore()
	st := memStack(150, 1, 0)
	st.Place = testBag(0)
	m.items[150] = st // legacy row, unmarked
	got, err := MergeIn(ctx, m, memOp("shop:o1"), 150, 0, 2, 99, "STORE")
	if err != nil || !got.TestMarked() || !m.items[150].TestMark {
		t.Fatalf("merge in for a test account %+v %v", got, err)
	}
	plain := memStack(151, 1, 1)
	mustCreate(t, m, plain, nil)
	if got, err := MergeIn(ctx, m, memOp("shop:o2"), 151, 0, 2, 99, "STORE"); err != nil || got.TestMarked() {
		t.Fatalf("merge in for a regular account %+v %v", got, err)
	}
}
