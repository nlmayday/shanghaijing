package persist_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// timedState carries every saved status shape: a plain status, a
// damage-over-time instance with its locked snapshot and landed ticks, a
// carried handler instance with its exported state, and a shield.
func timedState(atMs int64) port.CharacterState {
	st := state(atMs, 1500)
	var snap attr.Snapshot
	snap.PanelVersion, snap.Layer, snap.MoveSpeedCap = 7, attr.LayerCombat, 9000
	snap.Values[0], snap.Values[attr.NumStats-1] = 1200, 33
	snap.Conditional = []attr.Source{{ID: "s1", Stat: attr.StatAtkMax, Layer: attr.LayerCombat, Raw: 15,
		Conditions: []attr.ConditionTag{"c1"}}}
	dot := combat.NewDot("skill:qmj_a3", "burn", snap, num.RatioFP(2500), 4, num.Millis(atMs-2000),
		num.Millis(9000), num.Millis(1000))
	dot.Stacks, dot.CanTrigger = 2, true
	st.Statuses = []port.Status{
		{Status: "haste", Effect: "e_haste", Skill: "qmj_a1", Stacks: 1, Value: 300,
			AppliedUnixMs: atMs - 1000, ExpiresUnixMs: atMs + 20000, FromSelf: true},
		{Status: "burn", Effect: "e_burn", Skill: "qmj_a3", Stacks: 2, AppliedUnixMs: atMs - 2000,
			ExpiresUnixMs: atMs + 7000, Dot: &dot, Ticked: 2},
		{Status: "ward", Effect: "e_ward", Stacks: 1, AppliedUnixMs: atMs - 500, ExpiresUnixMs: 0,
			IntervalMs: 1500, Ticked: 1, Handler: "h_ward", HandlerState: []byte{0, 1, 2, 255}},
	}
	st.Shields = []port.Shield{{ID: "sh1", Kind: "ward", Remaining: 420, ExpiresUnixMs: atMs + 6000},
		{ID: "sh2", Kind: "skin", Remaining: 10}}
	return st
}

// Statuses (with the damage-over-time and handler fields) and shields come
// back exactly as saved, absolute expiries included; the store keeps them
// verbatim (expired-at-join filtering is the world's).
func TestWorldStateStatusesAndShieldsRoundTrip(t *testing.T) {
	t.Parallel()
	_, s := worldFixture(t)
	ctx := context.Background()
	in := timedState(w0.UnixMilli())
	if applied, err := s.Save(ctx, in); err != nil || !applied {
		t.Fatalf("save %v %v", applied, err)
	}
	got, found, err := s.Load(ctx, 101)
	if err != nil || !found {
		t.Fatalf("load %v %v", found, err)
	}
	if !reflect.DeepEqual(got.Statuses, in.Statuses) {
		t.Errorf("statuses\n got %+v\nwant %+v", got.Statuses, in.Statuses)
	}
	if !reflect.DeepEqual(got.Shields, in.Shields) {
		t.Errorf("shields got %+v want %+v", got.Shields, in.Shields)
	}
}

// A snapshot without statuses or shields loads them as empty, and a newer
// snapshot without them clears the older ones (whole-row replace).
func TestWorldStateStatusesReplacedWholeRow(t *testing.T) {
	t.Parallel()
	_, s := worldFixture(t)
	ctx := context.Background()
	at := w0.UnixMilli()
	if _, err := s.Save(ctx, timedState(at)); err != nil {
		t.Fatalf("save: %v", err)
	}
	if applied, err := s.Save(ctx, state(at+1000, 1600)); err != nil || !applied {
		t.Fatalf("newer save %v %v", applied, err)
	}
	got, _, err := s.Load(ctx, 101)
	if err != nil || len(got.Statuses) != 0 || len(got.Shields) != 0 {
		t.Errorf("loaded %+v %v, want no statuses or shields", got, err)
	}
}
