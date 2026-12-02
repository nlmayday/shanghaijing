package itemdb_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// ledgerRow is one item_events row as the tests read it.
type ledgerRow struct {
	typ, from, to, request, root, config string
	before, after                        int64
}

func ledger(t *testing.T, f *persisttest.Fixture, itemID int64) []ledgerRow {
	t.Helper()
	rows, err := f.Pool.Query(context.Background(), `SELECT event_type, coalesce(from_location, ''), to_location,
		request_id, root_event_id, config_hash, amount_before, amount_after FROM item_events
		WHERE item_id = $1 ORDER BY event_id`, itemID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []ledgerRow
	for rows.Next() {
		var r ledgerRow
		if err := rows.Scan(&r.typ, &r.from, &r.to, &r.request, &r.root, &r.config, &r.before, &r.after); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// Create, move and destroy each write one ledger row with the request ID,
// root event, from and to locations and the configuration hash, and queue
// one asset.instance.* event; the version goes up by one per change.
func TestCreateMoveDestroyWriteLedger(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	it := create(t, f, seq, material(5001, 10, 0), nil)
	if it.Version != 0 || it.Place.Location != instance.LocBag {
		t.Fatalf("created %+v", it)
	}
	var events []string
	type change func(context.Context, *itemdb.Store, *instance.Op, int64) (instance.Item, error)
	moveTo := func(p instance.Place) change {
		return func(ctx context.Context, tx *itemdb.Store, op *instance.Op, v int64) (instance.Item, error) {
			return instance.Move(ctx, tx, op, 5001, v, p)
		}
	}
	steps := []struct {
		root string
		fn   change
	}{
		{"cmd:move-1", moveTo(bagPlace(3))},
		{"cmd:move-2", moveTo(instance.InSlot(instance.LocCharWarehouse, whA, "CHAR_WAREHOUSE", 0, charA))},
		{"cmd:move-3", moveTo(bagPlace(4))}, // the warehouse has no discard edge: back to the bag first
		{"cmd:discard-1", func(ctx context.Context, tx *itemdb.Store, op *instance.Op, v int64) (instance.Item, error) {
			return instance.Destroy(ctx, tx, op, 5001, v, instance.LocDestroyed)
		}},
	}
	for i, s := range steps {
		op := newOp(s.root, seq)
		if err := inTx(t, f, func(tx *itemdb.Store) error {
			got, err := s.fn(context.Background(), tx, op, it.Version)
			if err == nil {
				it = got
			}
			return err
		}); err != nil {
			t.Fatalf("step %d (%s): %v", i, s.root, err)
		}
		for _, e := range op.Events() {
			events = append(events, e.Name)
			if e.RequestID != op.RequestID || e.RootEventID != s.root {
				t.Errorf("event %s: request %q root %q", e.Name, e.RequestID, e.RootEventID)
			}
		}
		if it.Version != int64(i+1) {
			t.Errorf("after step %d version %d, want %d", i, it.Version, i+1)
		}
	}
	want := []ledgerRow{
		{"CREATED", "", "BAG", "req-drop:death-1:1", "drop:death-1:1", "cfg-1", 0, 10},
		{"MOVED", "BAG", "BAG", "req-cmd:move-1", "cmd:move-1", "cfg-1", 10, 10},
		{"MOVED", "BAG", "CHAR_WAREHOUSE", "req-cmd:move-2", "cmd:move-2", "cfg-1", 10, 10},
		{"MOVED", "CHAR_WAREHOUSE", "BAG", "req-cmd:move-3", "cmd:move-3", "cfg-1", 10, 10},
		{"DESTROYED", "BAG", "DESTROYED", "req-cmd:discard-1", "cmd:discard-1", "cfg-1", 10, 0},
	}
	got := ledger(t, f, 5001)
	if len(got) != len(want) {
		t.Fatalf("ledger %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ledger[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	wantEvents := []string{instance.EventMoved, instance.EventMoved, instance.EventMoved, instance.EventDestroyed}
	if len(events) != len(wantEvents) {
		t.Fatalf("events %v", events)
	}
	for i := range wantEvents {
		if events[i] != wantEvents[i] {
			t.Errorf("event[%d] = %s, want %s", i, events[i], wantEvents[i])
		}
	}
	reconcile(t, f)
}

// The created event carries the fields of 06_data/03 §5.
func TestCreateQueuesCreatedEvent(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	it, eq := sword(5101, 0)
	op := newOp("drop:death-2:1", seq)
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		_, err := instance.Create(context.Background(), tx, op, it, eq)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ev := op.Events()
	if len(ev) != 1 || ev[0].Name != instance.EventCreated || ev[0].TestMarked {
		t.Fatalf("events %+v", ev)
	}
	fields := map[string]string{}
	for _, fl := range ev[0].Fields {
		fields[fl.Key] = fl.Str
	}
	for k, v := range map[string]string{"instance_id": "5101", "template": "eq_sword_01", "quality": "q_ling",
		"binding": "UNBOUND", "source_ref": "drop:death-2:1", "source_type": "NATURAL", "map_id": "w01"} {
		if fields[k] != v {
			t.Errorf("field %s = %q, want %q", k, fields[k], v)
		}
	}
}

// A new instance must point to a valid generating root event; without one
// nothing is written.
func TestCreateNeedsRootEvent(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	for i, root := range []string{"", "loot:1", "drop:"} {
		it := material(int64(5201+i), 5, i)
		it.RootEventID = root
		err := inTx(t, f, func(tx *itemdb.Store) error {
			_, err := instance.Create(context.Background(), tx, newOp("cmd:create", seq), it, nil)
			return err
		})
		if !errors.Is(err, instance.ErrRootEvent) {
			t.Errorf("root %q: %v, want ErrRootEvent", root, err)
		}
	}
	if n := count(t, f, `SELECT count(*) FROM items`); n != 0 {
		t.Errorf("%d items written", n)
	}
}

// A command carrying an old version is refused with the current summary
// and changes nothing.
func TestStaleVersionReturnsCurrent(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	create(t, f, seq, material(5301, 4, 0), nil)
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		_, err := instance.Move(context.Background(), tx, newOp("cmd:m1", seq), 5301, 0, bagPlace(1))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	err := inTx(t, f, func(tx *itemdb.Store) error {
		_, err := instance.Move(context.Background(), tx, newOp("cmd:m2", seq), 5301, 0, bagPlace(2))
		return err
	})
	var ve *instance.VersionError
	if !errors.As(err, &ve) || ve.Current.Version != 1 || ve.Current.Place.Slot != 1 || ve.Expected != 0 {
		t.Fatalf("stale move: %v (%+v)", err, ve)
	}
	if got := load(t, f, 5301); got.Place.Slot != 1 || got.Version != 1 {
		t.Errorf("after refusal %+v", got)
	}
}

// The equipment generation input round-trips; equipment without it, or a
// stack with it, is refused.
func TestEquipmentGenerationInput(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	it, eq := sword(5401, 0)
	eq.Lineage = []int64{1, 2, 3}
	create(t, f, seq, it, eq)
	var got instance.Equipment
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		var err error
		got, err = tx.LoadEquipment(context.Background(), 5401)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got.QualityID != "q_ling" || got.AptitudeMicro != 1_050_000 || len(got.Affixes) != 1 || got.Affixes[0].Value != 120 ||
		len(got.Lineage) != 3 || got.RuleVersion != "gen-v1" || got.EnhanceLevel != 0 || got.ReforgeSlot != nil {
		t.Errorf("equipment %+v", got)
	}
	noInput, _ := sword(5402, 1)
	stackWithInput := material(5403, 2, 2)
	for name, c := range map[string]struct {
		it instance.Item
		eq *instance.Equipment
	}{"equipment without input": {noInput, nil}, "stack with input": {stackWithInput, eq}} {
		err := inTx(t, f, func(tx *itemdb.Store) error {
			_, err := instance.Create(context.Background(), tx, newOp("cmd:bad", seq), c.it, c.eq)
			return err
		})
		if !errors.Is(err, instance.ErrBadInput) {
			t.Errorf("%s: %v, want ErrBadInput", name, err)
		}
	}
}
