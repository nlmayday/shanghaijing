package itemdb_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

func markTestAccount(t *testing.T, f *persisttest.Fixture, acct int64) {
	t.Helper()
	if _, err := f.Pool.Exec(context.Background(), `UPDATE accounts SET is_test = true WHERE account_id = $1`, acct); err != nil {
		t.Fatal(err)
	}
}

// ISS-407: OwnerIsTest reads accounts.is_test through the character or
// the account warehouse owner; an ownerless place is not a test owner.
func TestOwnerIsTest(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	markTestAccount(t, f, acctB)
	cases := []struct {
		name string
		p    instance.Place
		want bool
	}{
		{"regular character", bagPlace(0), false},
		{"test character", instance.InSlot(instance.LocBag, bagB, "BAG", 0, charB), true},
		{"test account warehouse", instance.InAccountWarehouse(999, 0, acctB), true},
		{"regular account warehouse", instance.InAccountWarehouse(999, 0, acctA), false},
		{"ground", instance.AtRef(instance.LocGround, 5, 0), false},
		{"unknown character", instance.InSlot(instance.LocBag, 1, "BAG", 0, 9999), false},
	}
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		for _, c := range cases {
			for range 2 { // the second read comes from the transaction's cache
				got, err := tx.OwnerIsTest(context.Background(), c.p)
				if err != nil {
					return err
				}
				if got != c.want {
					t.Errorf("%s: %v, want %v", c.name, got, c.want)
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// The mark is written with the row: an instance created for a test
// account is stored marked and reads back marked; one picked up from the
// ground by a test account gets the mark in the move's UPDATE; a regular
// account's instance stays unmarked.
func TestTestMarkPersisted(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	markTestAccount(t, f, acctB)
	seq := id.NewSequence(2_000_000)
	forB := material(6201, 2, 0)
	forB.Place = instance.InSlot(instance.LocBag, bagB, "BAG", 0, charB)
	create(t, f, seq, forB, nil)
	if got := load(t, f, 6201); !got.TestMark || !got.TestMarked() {
		t.Errorf("created for a test account: %+v", got)
	}
	create(t, f, seq, material(6202, 2, 0), nil)
	if got := load(t, f, 6202); got.TestMark {
		t.Errorf("created for a regular account is marked")
	}
	drop := material(6203, 1, 0)
	drop.Place = instance.AtRef(instance.LocGround, 78, 0)
	create(t, f, seq, drop, nil)
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		_, err := instance.Move(context.Background(), tx, newOp("cmd:pick", seq), 6203, 0,
			instance.InSlot(instance.LocBag, bagB, "BAG", 1, charB))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, f, `SELECT count(*) FROM items WHERE item_id = 6203 AND test_marked`); n != 1 {
		t.Error("ground pickup by a test account not marked in the database")
	}
	reconcile(t, f)
}
