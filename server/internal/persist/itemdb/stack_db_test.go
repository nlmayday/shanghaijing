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

const stackLimit = 99 // the caller reads it from item_templates.stack_limit_count

func liveTotal(t *testing.T, f *persisttest.Fixture, template string) int {
	t.Helper()
	return count(t, f, `SELECT coalesce(sum(amount), 0)::int FROM items WHERE template_id = $1
		AND location NOT IN ('CONSUMED', 'DESTROYED')`, template)
}

// 15 §6.1: a split takes 1 … amount−1 into a new stack that keeps template,
// binding, source and root event; a merge puts it back; the total is
// conserved at every step and a fully merged source becomes CONSUMED.
func TestSplitAndMergeConserveAmount(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	src := material(7001, 10, 0)
	src.Binding, src.BoundOwnerID = instance.BoundToCharacter, charA
	create(t, f, seq, src, nil)
	ctx := context.Background()
	for _, bad := range []int64{0, 10, 11, -1} {
		err := inTx(t, f, func(tx *itemdb.Store) error {
			_, _, err := instance.Split(ctx, tx, newOp("cmd:bad-split", seq), 7001, 0, bad, 7002, bagPlace(1))
			return err
		})
		if !errors.Is(err, instance.ErrSplitAmount) {
			t.Errorf("split %d: %v, want ErrSplitAmount", bad, err)
		}
	}
	var s, c instance.Item
	op := newOp("cmd:split", seq)
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		var err error
		s, c, err = instance.Split(ctx, tx, op, 7001, 0, 3, 7002, bagPlace(1))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if s.Amount != 7 || c.Amount != 3 || c.TemplateID != src.TemplateID || c.Binding != instance.BoundToCharacter ||
		c.BoundOwnerID != charA || c.Source != src.Source || c.RootEventID != src.RootEventID {
		t.Errorf("after split src %+v child %+v", s, c)
	}
	if got := liveTotal(t, f, "mat_iron"); got != 10 {
		t.Errorf("total after split %d", got)
	}
	if ev := op.Events(); len(ev) != 1 || ev[0].Name != instance.EventMoved {
		t.Errorf("split events %+v", ev)
	}
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		_, _, err := instance.Merge(ctx, tx, newOp("cmd:merge", seq), 7002, 0, 7001, 1, 3, stackLimit)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := load(t, f, 7001); got.Amount != 10 {
		t.Errorf("merged target %+v", got)
	}
	if got := load(t, f, 7002); got.Place.Location != instance.LocConsumed {
		t.Errorf("emptied source %+v", got.Place)
	}
	if got := liveTotal(t, f, "mat_iron"); got != 10 {
		t.Errorf("total after merge %d", got)
	}
	if n := count(t, f, `SELECT count(*) FROM item_events WHERE event_type IN ('SPLIT', 'MERGED')`); n != 4 {
		t.Errorf("%d split/merge ledger rows, want 4", n)
	}
	reconcile(t, f)
}

// Stacks of different binding, bound owner, source class or template never
// merge, and a merge may not pass the template's stack limit.
func TestMergeRules(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seed(t, f)
	seq := id.NewSequence(1_000_000)
	create(t, f, seq, material(7101, 10, 0), nil)
	bound := material(7102, 5, 1)
	bound.Binding, bound.BoundOwnerID = instance.BoundToCharacter, charA
	create(t, f, seq, bound, nil)
	store := material(7103, 5, 2)
	store.Source.Class = "STORE"
	store.RootEventID = "shop:order-1"
	create(t, f, seq, store, nil)
	copper := material(7104, 5, 3)
	copper.TemplateID = "mat_copper"
	create(t, f, seq, copper, nil)
	create(t, f, seq, material(7105, 5, 4), nil)
	ctx := context.Background()
	merge := func(src, dst, amount, limit int64) error {
		return inTx(t, f, func(tx *itemdb.Store) error {
			_, _, err := instance.Merge(ctx, tx, newOp("cmd:merge", seq), src, 0, dst, 0, amount, limit)
			return err
		})
	}
	for name, src := range map[string]int64{"binding": 7102, "source class": 7103, "template": 7104} {
		if err := merge(src, 7101, 1, stackLimit); !errors.Is(err, instance.ErrStackMismatch) {
			t.Errorf("%s: %v, want ErrStackMismatch", name, err)
		}
	}
	if err := merge(7105, 7101, 5, 12); !errors.Is(err, instance.ErrStackLimit) {
		t.Errorf("over the limit: %v, want ErrStackLimit", err)
	}
	if err := merge(7105, 7101, 2, 12); err != nil {
		t.Errorf("partial merge within the limit: %v", err)
	}
	if got := liveTotal(t, f, "mat_iron"); got != 25 {
		t.Errorf("total %d, want 25", got)
	}
	reconcile(t, f)
}
