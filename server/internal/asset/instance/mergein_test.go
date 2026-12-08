package instance

import (
	"errors"
	"testing"
)

// ISS-277①：并入把一份新产出的数量加到已有的活堆叠上（没有来源实例）。账本一行 MERGED_IN，
// 前后位置都是这一堆所在的格，数量从原数到原数加并入量；根事件与请求取 op 的；版本加一。
func TestMergeIn(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(80, 2, 0), nil)
	op := memOp("compensation:rt1")
	got, err := MergeIn(ctx, m, op, 80, 0, 1, 20)
	if err != nil || got.Amount != 3 || got.Version != 1 || got.Place != bag(0) {
		t.Fatalf("merge in %+v %v", got, err)
	}
	last := m.ledger[len(m.ledger)-1]
	switch {
	case last.Type != "MERGED_IN", last.ItemID != 80, last.From == nil || *last.From != bag(0), last.To != bag(0):
		t.Errorf("ledger %+v", last)
	case last.AmountBefore != 2 || last.AmountAfter != 3:
		t.Errorf("ledger amounts %d → %d", last.AmountBefore, last.AmountAfter)
	case last.RootEventID != "compensation:rt1" || last.RequestID != op.RequestID:
		t.Errorf("ledger root %q request %q", last.RootEventID, last.RequestID)
	}
}

// 并入的拒绝：超过单格上限、数量不正、终态、装备、版本过期、上限非法，都不改行、不记账。
func TestMergeInRefusals(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(81, 19, 0), nil)
	sword, eq := memSword(82, bag(1))
	mustCreate(t, m, sword, eq)
	mustCreate(t, m, memStack(83, 1, 2), nil)
	if _, err := Destroy(ctx, m, memOp("cmd:d"), 83, 0, LocConsumed); err != nil {
		t.Fatal(err)
	}
	before := len(m.ledger)
	for name, c := range map[string]struct {
		id, ver, amount, limit int64
		want                   error
	}{
		"over limit": {81, 0, 2, 20, ErrStackLimit},
		"zero":       {81, 0, 0, 20, ErrSplitAmount},
		"terminal":   {83, 1, 1, 20, ErrTerminal},
		"equipment":  {82, 0, 1, 20, ErrStackMismatch},
		"stale":      {81, 5, 1, 20, nil},
		"bad limit":  {81, 0, 1, 0, ErrBadInput},
	} {
		_, err := MergeIn(ctx, m, memOp("cmd:"+name), c.id, c.ver, c.amount, c.limit)
		var ve *VersionError
		switch {
		case err == nil:
			t.Errorf("%s: accepted", name)
		case c.want == nil && !errors.As(err, &ve):
			t.Errorf("%s: %v, want a version error", name, err)
		case c.want != nil && !errors.Is(err, c.want):
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if len(m.ledger) != before {
		t.Errorf("refused merges wrote %d ledger rows", len(m.ledger)-before)
	}
}
