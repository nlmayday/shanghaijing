package realm_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests of the growth domain on a temporary schema (persist
// README §3), with the formal configuration and the asset executor as the
// game server wires them.

var t0 = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

const (
	acct  = int64(1)
	char  = int64(11)
	other = int64(12)
	bag   = int64(101)
	wh    = int64(102)
	bag2  = int64(111)
	cfg   = "cfg-1"
)

var errInjected = errors.New("injected commit failure")

var (
	snapOnce sync.Once
	snap     *gamedata.Snapshot
	snapErr  error
)

// formal loads data/config once.
func formal(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	snapOnce.Do(func() {
		_, file, _, _ := runtime.Caller(0)
		data := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			snapErr = err
			return
		}
		l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(t0)}
		snap, snapErr = l.Load(filepath.Join(data, "config"))
	})
	if snapErr != nil {
		t.Fatal(snapErr)
	}
	return snap
}

// rulesFor binds the formal realm rules for an environment.
func rulesFor(t *testing.T, env string) realm.Rules {
	t.Helper()
	s := formal(t)
	b := bind.Bind(s)
	if !b.Realm.OK() {
		t.Fatal(b.Realm.Err)
	}
	r, err := realm.BindRules(s, b.Realm.Params, env)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func capacities(t *testing.T) inventory.Rules {
	t.Helper()
	r, err := inventory.BindRules(formal(t))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// recorder keeps the events and checks each against the registry.
type recorder struct {
	mu      sync.Mutex
	reg     *telemetry.Registry
	evs     []telemetry.Event
	refused []error
}

func (r *recorder) Emit(ev telemetry.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.reg.Validate(&ev); err != nil {
		r.refused = append(r.refused, err)
	}
	r.evs = append(r.evs, ev)
	return nil
}

func (r *recorder) named(name string) []telemetry.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []telemetry.Event
	for _, ev := range r.evs {
		if ev.Name == name {
			out = append(out, ev)
		}
	}
	return out
}

type env struct {
	f      *persisttest.Fixture
	e      *tx.Executor
	ids    *id.Sequence
	clk    *clock.Fake
	rules  realm.Rules
	events *recorder
	failAt bool
}

func newEnv(t *testing.T, rules realm.Rules) *env {
	t.Helper()
	f := persisttest.New(t)
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, ids: id.NewSequence(50_000), clk: clock.NewFake(t0), rules: rules, events: &recorder{reg: reg}}
	v.seed(t)
	treg := tx.NewRegistry()
	if err := realm.Register(treg, realm.Deps{Rules: rules, Capacities: capacities(t), Tests: accounts(v)}); err != nil {
		t.Fatal(err)
	}
	v.e, err = tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: treg, Clock: v.clk, IDs: v.ids,
		ConfigHash: func() string { return cfg }, Log: slog.New(slog.DiscardHandler), Events: v.events,
		BeforeCommit: func(context.Context, tx.Command) error {
			if v.failAt {
				return errInjected
			}
			return nil
		},
		Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (v *env) seed(t *testing.T) {
	t.Helper()
	v.exec(t, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, acct, t0)
	for i, c := range []int64{char, other} {
		v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, $3, 'qmj', $4, '{}', $4, $5, $5)`,
			c, acct, i, "c"+string(rune('a'+i)), t0)
	}
	ctx := context.Background()
	if _, err := assetinit.Insert(ctx, v.f.Pool, char, acct, []assetinit.Container{{ID: bag, Kind: "BAG", Capacity: 60},
		{ID: wh, Kind: "CHAR_WAREHOUSE", Capacity: 120}}, nil, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := assetinit.Insert(ctx, v.f.Pool, other, acct, []assetinit.Container{{ID: bag2, Kind: "BAG", Capacity: 60}}, nil, t0); err != nil {
		t.Fatal(err)
	}
}

func (v *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := v.f.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
}

func (v *env) int(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := v.f.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return n
}

// progress is the stored node and cultivation of c.
func (v *env) progress(t *testing.T, c int64) (int64, int64) {
	t.Helper()
	var node, cult int64
	err := v.f.Pool.QueryRow(context.Background(), `SELECT realm_node, cultivation FROM character_progress
		WHERE character_id = $1`, c).Scan(&node, &cult)
	if errors.Is(err, pgx.ErrNoRows) {
		return 1, 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return node, cult
}

// capacity is c's container capacity of a kind.
func (v *env) capacity(t *testing.T, id int64) int64 {
	t.Helper()
	return v.int(t, `SELECT capacity FROM containers WHERE container_id = $1`, id)
}

// reachedCount counts node in c's node_reached.
func (v *env) reachedCount(t *testing.T, c int64, node int) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM character_progress, jsonb_array_elements(node_reached) e
		WHERE character_id = $1 AND (e->>'node')::int = $2`, c, node)
}

// credit posts amount of kill cultivation to c in its own transaction.
func (v *env) credit(t *testing.T, c, amount int64, business string) realm.Posted {
	t.Helper()
	p, err := v.tryCredit(c, amount, business, rrealm.SourceKill)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (v *env) tryCredit(c, amount int64, business string, src rrealm.CultivationSource) (realm.Posted, error) {
	var p realm.Posted
	err := pgx.BeginTxFunc(context.Background(), v.f.Pool, pgx.TxOptions{}, func(q pgx.Tx) error {
		var err error
		p, err = v.rules.Credit(context.Background(), q, realm.Entry{EntryID: int64(v.ids.Next()), CharacterID: c,
			Amount: amount, BaseAmount: amount, Multipliers: []byte(`{}`), Source: src, BusinessType: "KILL_SETTLEMENT",
			BusinessID: business, Leg: fmt.Sprintf("char:%d:kill", c), SourceClass: "NATURAL", RequestID: "req-" + business,
			RootEventID: "drop:" + business, ConfigHash: cfg, CreatedAt: v.clk.Now()})
		return err
	})
	return p, err
}

// breakthrough sends REALM_BREAKTHROUGH for c with the target node.
func (v *env) breakthrough(t *testing.T, c int64, req string, target uint32) *pb.AssetCommandResult {
	t.Helper()
	body := &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_REALM_BREAKTHROUGH,
		Body: &pb.AssetCommand_RealmBreakthrough{RealmBreakthrough: &pb.RealmBreakthrough{TargetNode: target}}}
	cmd, err := tx.FromProto(tx.ScopeCharacter, c, acct, body, v.clk.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd).Result
}

// atPerfection puts c at 炼气圆满 (node 4) with full cultivation.
func (v *env) atPerfection(t *testing.T, c int64) {
	t.Helper()
	v.credit(t, c, 1000+1500+2000+3500, "perfect")
	if n, cu := v.progress(t, c); n != 4 || cu != 3500 {
		t.Fatalf("setup: node %d cultivation %d, want 4 and 3500", n, cu)
	}
}

func accounts(v *env) realm.TestAccounts { return accountdb.New(v.f.Pool) }
