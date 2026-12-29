package itemdb_test

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// P2-S07i: items.acquired_at (00054) is written in the command's own
// transaction with the row it belongs to: set when an instance enters the
// bag, kept by a move to the warehouse, NULL (zero) for a ground drop.
func TestAcquiredAtPersisted(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	it, eq := sword(6101, 0)
	create(t, f, seq, it, eq)
	if got := load(t, f, 6101); !got.AcquiredAt.Equal(t0) {
		t.Errorf("created in the bag: acquired %v, want %v", got.AcquiredAt, t0)
	}
	later := t0.Add(time.Hour)
	err := inTx(t, f, func(tx *itemdb.Store) error {
		op := newOp("cmd:wh", seq)
		op.Now = later
		_, err := instance.Move(context.Background(), tx, op, 6101, 0,
			instance.InSlot(instance.LocCharWarehouse, whA, "CHAR_WAREHOUSE", 0, charA))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := load(t, f, 6101); !got.AcquiredAt.Equal(t0) {
		t.Errorf("moved to the warehouse: acquired %v, want unchanged %v", got.AcquiredAt, t0)
	}
	drop := material(6102, 2, 0)
	drop.Place = instance.AtRef(instance.LocGround, 77, 0)
	create(t, f, seq, drop, nil)
	if n := count(t, f, `SELECT count(*) FROM items WHERE item_id = 6102 AND acquired_at IS NULL`); n != 1 {
		t.Errorf("ground drop has an acquired time")
	}
}

// Rows from before 00054 have no acquired time (backfill: NULL, "unknown,
// not new").
func TestAcquiredAtColumnNullable(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	if n := count(t, f, `SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema()
		AND table_name = 'items' AND column_name = 'acquired_at' AND is_nullable = 'YES'
		AND data_type = 'timestamp with time zone'`); n != 1 {
		t.Errorf("items.acquired_at missing or wrong shape")
	}
}
