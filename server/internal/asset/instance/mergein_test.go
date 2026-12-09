package instance

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// ISS-277①：并入把一份新产出的数量加到已有的活堆叠上（没有来源实例）。账本一行 MERGED_IN，
// 前后位置都是这一堆所在的格，数量从原数到原数加并入量；根事件与请求取 op 的；版本加一。
func TestMergeIn(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(80, 2, 0), nil)
	op := memOp("compensation:rt1")
	op.Reason = "DEATH"
	got, err := MergeIn(ctx, m, op, 80, 0, 1, 20, "COMPENSATION")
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
	case last.Reason != "DEATH":
		t.Errorf("ledger reason %q, want the op's", last.Reason)
	}
}

// ISS-278：并入发一条 BUSINESS 事件 asset.instance.merged_in：实例、模板、增加的数量、来源类型
// （调用方给，补偿退还写 COMPENSATION）、来源引用（op 的根事件）、请求 ID，以及并入后的实例版本
// （去重键 request_id + instance_id + 版本）。测试来源的堆叠带测试标记。
func TestMergeInEmitsMergedIn(t *testing.T) {
	m := newMemStore()
	st := memStack(80, 2, 0)
	st.Source = Source{Class: "TEST"}
	mustCreate(t, m, st, nil)
	op := memOp("compensation:rt1")
	if _, err := MergeIn(ctx, m, op, 80, 0, 1, 20, "COMPENSATION"); err != nil {
		t.Fatal(err)
	}
	ev := op.Events()
	if EventMergedIn != "asset.instance.merged_in" {
		t.Fatalf("event name %q", EventMergedIn)
	}
	if len(ev) != 1 || ev[0].Name != EventMergedIn {
		t.Fatalf("events %+v, want one merged_in", ev)
	}
	e := ev[0]
	if e.RequestID != op.RequestID || e.RootEventID != "compensation:rt1" || !e.TestMarked || e.Character != 7 {
		t.Errorf("envelope %+v", e)
	}
	want := map[string]any{"instance_id": "80", "template": "mat_iron", "quantity": int64(1),
		"source_type": "COMPENSATION", "source_ref": "compensation:rt1", "request_id": op.RequestID,
		"state_version": int64(1)}
	if len(e.Fields) != len(want) {
		t.Errorf("fields %+v, want %d", e.Fields, len(want))
	}
	for _, f := range e.Fields {
		var got any = f.Str
		if f.Key == "quantity" || f.Key == "state_version" {
			got = f.Int
		}
		if want[f.Key] != got {
			t.Errorf("field %s = %v, want %v", f.Key, got, want[f.Key])
		}
	}
}

// ISS-278（总指挥 2026-12-09）：事件来源与实例来源分开。op 给了事件来源（补偿退还为 COMPENSATION）时，
// asset.instance.created 的 source_type 写它，实例自己的 source_class 保持原值（测试标记照旧）；
// 没给时 source_type 仍是实例来源。
func TestCreateEventSourceSeparateFromInstance(t *testing.T) {
	m := newMemStore()
	st := memStack(90, 1, 0)
	st.Source = Source{Class: "TEST"}
	st.RootEventID = "compensation:rt1"
	op := memOp("compensation:rt1")
	op.EventSourceType = "COMPENSATION"
	got, err := Create(ctx, m, op, st, nil)
	if err != nil || got.Source.Class != "TEST" || m.items[90].Source.Class != "TEST" {
		t.Fatalf("create %+v %v: the instance must keep its own source", got, err)
	}
	ev := op.Events()
	if len(ev) != 1 || !ev[0].TestMarked {
		t.Fatalf("events %+v", ev)
	}
	if f := fieldOf(ev[0], "source_type"); f != "COMPENSATION" {
		t.Errorf("created source_type %q, want COMPENSATION", f)
	}
	plain := memOp("drop:d2")
	if _, err := Create(ctx, m, plain, memStack(91, 1, 1), nil); err != nil {
		t.Fatal(err)
	}
	if f := fieldOf(plain.Events()[0], "source_type"); f != "NATURAL" {
		t.Errorf("created source_type %q without an event source, want the instance's NATURAL", f)
	}
	bad := memOp("compensation:rt9")
	bad.EventSourceType = "REFUND"
	if _, err := Create(ctx, m, bad, memStack(92, 1, 2), nil); !errors.Is(err, ErrBadInput) {
		t.Errorf("unknown event source: %v, want ErrBadInput", err)
	}
}

func fieldOf(ev telemetry.Event, key string) string {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f.Str
		}
	}
	return ""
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
		source                 string
		want                   error
	}{
		"over limit": {81, 0, 2, 20, "COMPENSATION", ErrStackLimit},
		"zero":       {81, 0, 0, 20, "COMPENSATION", ErrSplitAmount},
		"terminal":   {83, 1, 1, 20, "COMPENSATION", ErrTerminal},
		"equipment":  {82, 0, 1, 20, "COMPENSATION", ErrStackMismatch},
		"stale":      {81, 5, 1, 20, "COMPENSATION", nil},
		"bad limit":  {81, 0, 1, 0, "COMPENSATION", ErrBadInput},
		"no source":  {81, 0, 1, 20, "", ErrBadInput},
		"bad source": {81, 0, 1, 20, "REFUND", ErrBadInput},
	} {
		op := memOp("cmd:" + name)
		_, err := MergeIn(ctx, m, op, c.id, c.ver, c.amount, c.limit, c.source)
		if len(op.Events()) != 0 {
			t.Errorf("%s: a refused merge queued events", name)
		}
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
