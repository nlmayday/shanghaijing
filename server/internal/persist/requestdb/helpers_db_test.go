package requestdb_test

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// Integration tests of the asset command executor (asset/tx) on this
// package's Store against a temporary schema on the dev machine (persist
// README §3). The ITEM_MOVE test handler bumps the version of every item
// in the command's target list, in the listed order, so the business change
// and the result row share one transaction.

var t0 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

const (
	acctA, acctB = int64(1), int64(2)
	charA, charB = int64(11), int64(12)
	bagA, bagB   = int64(101), int64(102)
	itemX, itemY = int64(1001), int64(1002)
	itemZ        = int64(1003)
	walletA      = int64(2001)
	cfgHash      = "cfg-1"
	opMove       = pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE
	opSettings   = pb.AssetOperation_ASSET_OPERATION_SETTINGS_WRITE
	opSplit      = pb.AssetOperation_ASSET_OPERATION_STACK_SPLIT
)

type env struct {
	f       *persisttest.Fixture
	store   *requestdb.Store
	e       *tx.Executor
	reg     *tx.Registry
	ids     *id.Sequence
	timeout time.Duration
	runs    atomic.Int64
	// run replaces the default ITEM_MOVE body when set.
	run func(ctx context.Context, w *tx.Work) (tx.Outcome, error)
}

func newEnv(t *testing.T, timeout time.Duration) *env {
	t.Helper()
	f := persisttest.New(t)
	seed(t, f)
	v := &env{f: f, store: requestdb.New(f.Pool), ids: id.NewSequence(5000)}
	reg := tx.NewRegistry()
	must(t, reg.Register(tx.Handler{Operation: opMove, Scope: tx.ScopeCharacter, Events: []string{"asset.instance.moved"},
		Locks: func(c tx.Command) ([]tx.LockKey, error) {
			keys := []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}
			for _, it := range c.TargetIDs {
				keys = append(keys, tx.LockKey{Type: tx.ResItem, ID: it})
			}
			return keys, nil
		},
		Run: func(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
			v.runs.Add(1)
			if v.run != nil {
				return v.run(ctx, w)
			}
			return touch(ctx, w)
		}}))
	// The account command locks its account, then the target items; the
	// split command declares the reverse (items, account, character): the
	// executor's order (account → character → instance, DEC-2026-168②) must
	// keep the two from deadlocking. Both touch the target items.
	must(t, reg.Register(tx.Handler{Operation: opSettings, Scope: tx.ScopeAccount, Events: []string{"settings.changed"},
		Locks: func(c tx.Command) ([]tx.LockKey, error) {
			return append([]tx.LockKey{{Type: tx.ResAccount, ID: c.Actor}}, itemLocks(c)...), nil
		},
		Run: touch}))
	must(t, reg.Register(tx.Handler{Operation: opSplit, Scope: tx.ScopeCharacter, Events: []string{"asset.instance.moved"},
		Locks: func(c tx.Command) ([]tx.LockKey, error) {
			return append(itemLocks(c), tx.LockKey{Type: tx.ResAccount, ID: c.Account},
				tx.LockKey{Type: tx.ResCharacter, ID: c.Actor}), nil
		},
		Run: touch}))
	v.reg, v.timeout = reg, timeout
	v.e = v.executor(t, v.store, nil)
	return v
}

// executor builds an executor over store with the env's handlers.
func (v *env) executor(t *testing.T, store tx.Store, before func(context.Context, tx.Command) error) *tx.Executor {
	t.Helper()
	e, err := tx.NewExecutor(tx.Deps{Store: store, Registry: v.reg, Clock: clock.NewFake(t0), IDs: v.ids,
		ConfigHash: func() string { return cfgHash }, Log: slog.New(slog.DiscardHandler), BeforeCommit: before,
		Config: tx.Config{CommitTimeout: v.timeout, ResultRetention: 24 * time.Hour}})
	must(t, err)
	return e
}

// touch bumps each target item's version in the order the client listed
// them: without the executor's sorted locks, two crossing commands would
// deadlock here.
func touch(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	for _, it := range w.Cmd.TargetIDs {
		if _, err := w.Tx.Exec(ctx, `UPDATE items SET version = version + 1, updated_at = $2 WHERE item_id = $1`,
			it, w.Now); err != nil {
			return tx.Outcome{}, err
		}
	}
	return tx.Success(nil), nil
}

func itemLocks(c tx.Command) []tx.LockKey {
	keys := make([]tx.LockKey, 0, len(c.TargetIDs))
	for _, it := range c.TargetIDs {
		keys = append(keys, tx.LockKey{Type: tx.ResItem, ID: it})
	}
	return keys
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func seed(t *testing.T, f *persisttest.Fixture) {
	t.Helper()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatalf("seed %q: %v", sql, err)
		}
	}
	for i, a := range []int64{acctA, acctB} {
		c := []int64{charA, charB}[i]
		exec(`INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, a, t0)
		exec(`INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', $3, '{}', $3, $4, $4)`,
			c, a, fmt.Sprintf("c%d", c), t0)
		exec(`INSERT INTO containers (container_id, kind, owner_character_id, capacity, created_at, updated_at)
			VALUES ($1, 'BAG', $2, 30, $3, $3)`, []int64{bagA, bagB}[i], c, t0)
	}
	for slot, it := range []int64{itemX, itemY, itemZ} {
		exec(`INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
			container_id, container_kind, slot, owner_character_id, created_at, updated_at)
			VALUES ($1, 'STACK', 'mat_iron', 5, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $2, 'BAG', $3, $4, $5, $5)`,
			it, bagA, slot, charA, t0)
	}
	exec(`INSERT INTO wallets (wallet_id, owner_character_id, currency_id, created_at, updated_at)
		VALUES ($1, $2, 'spirit_stone', $3, $3)`, walletA, charA, t0)
}

func moveCmd(t *testing.T, actor int64, req string, items ...int64) tx.Command {
	t.Helper()
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = strconv.FormatInt(it, 10)
	}
	acct := map[int64]int64{charA: acctA, charB: acctB}[actor]
	c, err := tx.FromProto(tx.ScopeCharacter, actor, acct, &pb.AssetCommand{RequestId: req, Operation: opMove,
		TargetIds: ids, Body: &pb.AssetCommand_ItemMove{ItemMove: &pb.ItemMove{}}}, t0, 7)
	must(t, err)
	return c
}

func (v *env) version(t *testing.T, item int64) int64 {
	t.Helper()
	var n int64
	must(t, v.f.Pool.QueryRow(context.Background(), `SELECT version FROM items WHERE item_id = $1`, item).Scan(&n))
	return n
}

func (v *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	must(t, v.f.Pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

func (v *env) results(t *testing.T, req string) int {
	t.Helper()
	return v.count(t, `SELECT count(*) FROM asset_requests WHERE request_id = $1`, req)
}

// faultStore wraps the store's transactions to fail the commit: "lost"
// commits and then reports an error (the response never arrived), "fail"
// rolls back and reports an error.
type faultStore struct {
	*requestdb.Store
	mode string
}

func (s faultStore) Begin(ctx context.Context) (tx.Tx, error) {
	t, err := s.Store.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return faultTx{Tx: t, mode: s.mode}, nil
}

type faultTx struct {
	tx.Tx
	mode string
}

var errLost = fmt.Errorf("connection reset before the commit reply")

func (t faultTx) Commit(ctx context.Context) error {
	if t.mode == "fail" {
		_ = t.Tx.Rollback(ctx)
		return errLost
	}
	if err := t.Tx.Commit(ctx); err != nil {
		return err
	}
	return errLost
}
