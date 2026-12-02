package itemdb_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

func move(t *testing.T, f *persisttest.Fixture, seq *id.Sequence, root string, itemID, ver int64, to instance.Place) error {
	t.Helper()
	return inTx(t, f, func(tx *itemdb.Store) error {
		_, err := instance.Move(context.Background(), tx, newOp(root, seq), itemID, ver, to)
		return err
	})
}

// §3 invariant 1: a live instance has exactly one place and one owner. A
// move into an occupied slot, a slot beyond capacity, another character's
// bag or a container of the wrong kind is refused and changes nothing; the
// database itself refuses a second location written by hand.
func TestOneLocationOneOwner(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	it, eq := sword(6001, 0)
	create(t, f, seq, it, eq)
	create(t, f, seq, material(6002, 3, 1), nil)
	refused := map[string]instance.Place{
		"occupied slot":           bagPlace(1),
		"beyond capacity":         bagPlace(bagCap),
		"another character's bag": instance.InSlot(instance.LocBag, bagB, "BAG", 0, charA),
		"stranger as owner":       instance.InSlot(instance.LocBag, bagB, "BAG", 0, charB),
		"wrong container kind":    instance.InSlot(instance.LocBag, whA, "BAG", 0, charA),
		"bag without container":   instance.InSlot(instance.LocBag, 0, "BAG", 2, charA),
	}
	for name, to := range refused {
		if err := move(t, f, seq, "cmd:"+name, 6001, 0, to); !errors.Is(err, instance.ErrSlotInvalid) {
			t.Errorf("%s: %v, want ErrSlotInvalid", name, err)
		}
	}
	if got := load(t, f, 6001); got.Place != bagPlace(0) || got.Version != 0 {
		t.Errorf("after refusals %+v", got.Place)
	}
	if n := count(t, f, `SELECT count(*) FROM items WHERE item_id = 6001`); n != 1 {
		t.Errorf("%d rows for one instance", n)
	}
	if _, err := f.Pool.Exec(context.Background(), `UPDATE items SET location_ref_id = 9 WHERE item_id = 6001`); pgCode(err) != "23514" {
		t.Errorf("second location by hand: %v, want check_violation", err)
	}
	reconcile(t, f)
}

// TX-014 and the registered edges: ground straight to equipped, or a new
// instance created already equipped, is refused.
func TestOnlyRegisteredEdges(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	it, eq := sword(6101, 0)
	it.Place = instance.AtRef(instance.LocGround, 9101, 0)
	create(t, f, seq, it, eq)
	if err := move(t, f, seq, "cmd:e1", 6101, 0, instance.Equipped(eqA, "weapon", charA)); !errors.Is(err, instance.ErrEdgeNotAllowed) {
		t.Errorf("ground to equipped: %v", err)
	}
	if err := move(t, f, seq, "cmd:p1", 6101, 0, bagPlace(0)); err != nil {
		t.Fatalf("pickup: %v", err)
	}
	if err := move(t, f, seq, "cmd:e2", 6101, 1, instance.Equipped(eqA, "weapon", charA)); err != nil {
		t.Errorf("bag to equipped: %v", err)
	}
	direct, eq2 := sword(6102, 1)
	direct.Place = instance.Equipped(eqA, "ring", charA)
	err := inTx(t, f, func(tx *itemdb.Store) error {
		_, err := instance.Create(context.Background(), tx, newOp("cmd:c", seq), direct, eq2)
		return err
	})
	if !errors.Is(err, instance.ErrEdgeNotAllowed) {
		t.Errorf("create equipped: %v", err)
	}
	reconcile(t, f)
}

// §3 invariant 2: a consumed or destroyed instance cannot move, be equipped,
// be destroyed again or serve as a split or merge input; the database
// refuses any UPDATE of a terminal row.
func TestTerminalInstanceIsFrozen(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	create(t, f, seq, material(6201, 5, 0), nil)
	create(t, f, seq, material(6202, 5, 1), nil)
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		_, err := instance.Destroy(context.Background(), tx, newOp("cmd:use", seq), 6201, 0, instance.LocConsumed)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	attempts := map[string]func(*itemdb.Store) error{
		"move": func(tx *itemdb.Store) error {
			_, err := instance.Move(ctx, tx, newOp("cmd:t1", seq), 6201, 1, bagPlace(2))
			return err
		},
		"equip": func(tx *itemdb.Store) error {
			_, err := instance.Move(ctx, tx, newOp("cmd:t2", seq), 6201, 1, instance.Equipped(eqA, "weapon", charA))
			return err
		},
		"destroy again": func(tx *itemdb.Store) error {
			_, err := instance.Destroy(ctx, tx, newOp("cmd:t3", seq), 6201, 1, instance.LocDestroyed)
			return err
		},
		"split input": func(tx *itemdb.Store) error {
			_, _, err := instance.Split(ctx, tx, newOp("cmd:t4", seq), 6201, 1, 1, 6299, bagPlace(3))
			return err
		},
		"merge input": func(tx *itemdb.Store) error {
			_, _, err := instance.Merge(ctx, tx, newOp("cmd:t5", seq), 6201, 1, 6202, 0, 1, 99)
			return err
		},
	}
	for name, fn := range attempts {
		if err := inTx(t, f, fn); !errors.Is(err, instance.ErrTerminal) {
			t.Errorf("%s: %v, want ErrTerminal", name, err)
		}
	}
	if _, err := f.Pool.Exec(ctx, `UPDATE items SET location = 'BAG', container_id = $1, container_kind = 'BAG', slot = 5
		WHERE item_id = 6201`, bagA); pgCode(err) != "23001" {
		t.Errorf("reviving a terminal row by hand: %v, want restrict_violation", err)
	}
	reconcile(t, f)
}

// Two commands race for one instance at the same version: exactly one
// commits, the other is refused with the current summary.
func TestConcurrentMovesOneWins(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	create(t, f, seq, material(6301, 2, 0), nil)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = move(t, f, seq, []string{"cmd:r1", "cmd:r2"}[i], 6301, 0, bagPlace(5+i))
		}()
	}
	wg.Wait()
	wins, stale := 0, 0
	for _, err := range errs {
		var ve *instance.VersionError
		switch {
		case err == nil:
			wins++
		case errors.As(err, &ve):
			stale++
		default:
			t.Errorf("unexpected: %v", err)
		}
	}
	if wins != 1 || stale != 1 {
		t.Errorf("wins %d stale %d", wins, stale)
	}
	if n := count(t, f, `SELECT count(*) FROM item_events WHERE item_id = 6301`); n != 2 {
		t.Errorf("%d ledger rows, want CREATED and one MOVED", n)
	}
	reconcile(t, f)
}

// Locks are taken in ascending ID order whatever order the caller names
// them, so two transactions locking the same pair in opposite orders never
// deadlock.
func TestLockOrderNeverDeadlocks(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	create(t, f, seq, material(6401, 2, 0), nil)
	create(t, f, seq, material(6402, 2, 1), nil)
	for round := 0; round < 50; round++ {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, ids := range [][]int64{{6401, 6402}, {6402, 6401}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = inTx(t, f, func(tx *itemdb.Store) error {
					_, err := tx.Lock(context.Background(), ids...)
					return err
				})
			}()
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatalf("round %d: %v (SQLSTATE %s)", round, err, pgCode(err))
			}
		}
	}
}

// A transaction that fails midway leaves no instance, no position change
// and no ledger row behind.
func TestFailedTransactionLeavesNothing(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	create(t, f, seq, material(6501, 6, 0), nil)
	injected := errors.New("injected commit failure")
	err := inTx(t, f, func(tx *itemdb.Store) error {
		ctx := context.Background()
		if _, err := instance.Create(ctx, tx, newOp("drop:death-9:1", seq), material(6502, 1, 1), nil); err != nil {
			return err
		}
		if _, err := instance.Move(ctx, tx, newOp("cmd:f1", seq), 6501, 0, bagPlace(7)); err != nil {
			return err
		}
		if _, _, err := instance.Split(ctx, tx, newOp("cmd:f2", seq), 6501, 1, 2, 6503, bagPlace(8)); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatalf("got %v", err)
	}
	if got := load(t, f, 6501); got.Place != bagPlace(0) || got.Amount != 6 || got.Version != 0 {
		t.Errorf("instance changed: %+v", got)
	}
	if n := count(t, f, `SELECT count(*) FROM items WHERE item_id IN (6502, 6503)`); n != 0 {
		t.Errorf("%d rolled-back instances remain", n)
	}
	if n := count(t, f, `SELECT count(*) FROM item_events`); n != 1 {
		t.Errorf("%d ledger rows, want only the first CREATED", n)
	}
	if n := count(t, f, `SELECT version FROM containers WHERE container_id = $1`, bagA); n != 1 {
		t.Errorf("bag version %d, want 1 (one committed create)", n)
	}
}
