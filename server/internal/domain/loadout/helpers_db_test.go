package loadout_test

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/loadout"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests of the loadout domain on a temporary schema (persist
// README §3), with the formal configuration, the wallet ledger and the
// asset executor as the game server wires them.

var t0 = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

const (
	acct     = int64(1)
	char     = int64(11) // qmj
	walletID = int64(901)
	stone    = "spirit_stone"
	cfg      = "cfg-1"
)

var errInjected = errors.New("injected commit failure")

var (
	snapOnce sync.Once
	snap     *gamedata.Snapshot
	snapErr  error
)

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

// formalRules binds the loadout rules from the formal configuration.
func formalRules(t *testing.T) loadout.Rules {
	t.Helper()
	s := formal(t)
	b := bind.Bind(s)
	if !b.Skill.OK() || !b.Realm.OK() {
		t.Fatalf("bind: skill %v realm %v", b.Skill.Err, b.Realm.Err)
	}
	r, err := loadout.BindRules(s, b.Skill.Params, b.Realm.Params)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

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

type env struct {
	f      *persisttest.Fixture
	e      *tx.Executor
	clk    *clock.Fake
	ledger *wallet.Ledger
	rules  loadout.Rules
	events *recorder
	failAt bool
	funds  int
}

func newEnv(t *testing.T, balance int64) *env {
	t.Helper()
	f := persisttest.New(t)
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, clk: clock.NewFake(t0), rules: formalRules(t), events: &recorder{reg: reg}}
	v.exec(t, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, acct, t0)
	v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
		create_request_id, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', 'ca', '{}', 'ca', $3, $3)`, char, acct, t0)
	ctx := context.Background()
	if _, err := assetinit.Insert(ctx, f.Pool, char, acct, nil, []assetinit.Wallet{{ID: walletID, Currency: stone}}, t0); err != nil {
		t.Fatal(err)
	}
	cur, err := wallet.CurrenciesFromRows(formal(t).ActiveRows("eco/currencies"))
	if err != nil {
		t.Fatal(err)
	}
	ids := id.NewSequence(70_000)
	db := accountdb.New(f.Pool)
	if v.ledger, err = wallet.NewLedger(wallet.Deps{Store: walletdb.New(f.Pool), Clock: v.clk, IDs: ids, Currencies: cur,
		TestAccounts: db, Events: v.events}); err != nil {
		t.Fatal(err)
	}
	v.fund(t, balance)
	treg := tx.NewRegistry()
	if err := loadout.Register(treg, loadout.Deps{Rules: v.rules, Ledger: v.ledger, Tests: db}); err != nil {
		t.Fatal(err)
	}
	v.e, err = tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: treg, Clock: v.clk, IDs: ids,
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

// fund credits the wallet through the ledger (a natural income).
func (v *env) fund(t *testing.T, amount int64) {
	t.Helper()
	if amount == 0 {
		return
	}
	v.funds++
	key := "fund" + string(rune('a'+v.funds))
	if _, err := v.ledger.Post(context.Background(), wallet.Posting{WalletID: walletID, Direction: wallet.Credit,
		Amount: amount, BusinessType: "TEST_FUND", BusinessID: key, Leg: "char:11:fund", Source: wallet.SourceNatural,
		RequestID: key, RootEventID: key}); err != nil {
		t.Fatal(err)
	}
}

func (v *env) balance(t *testing.T) int64 {
	t.Helper()
	w, err := v.ledger.Wallet(context.Background(), walletID)
	if err != nil {
		t.Fatal(err)
	}
	return w.Balance
}

// atNode puts the character at a realm node.
func (v *env) atNode(t *testing.T, node int) {
	t.Helper()
	v.exec(t, `INSERT INTO character_progress (character_id, realm_node, cultivation, version, updated_at)
		VALUES ($1, $2, 0, 1, $3) ON CONFLICT (character_id) DO UPDATE SET realm_node = EXCLUDED.realm_node,
		version = character_progress.version + 1`, char, node, t0)
}

func (v *env) run(t *testing.T, req string, op pb.AssetOperation, body *pb.AssetCommand) *pb.AssetCommandResult {
	t.Helper()
	body.RequestId, body.Operation = req, op
	cmd, err := tx.FromProto(tx.ScopeCharacter, char, acct, body, v.clk.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd).Result
}

func (v *env) setBar(t *testing.T, req string, bar ...string) *pb.AssetCommandResult {
	t.Helper()
	return v.run(t, req, pb.AssetOperation_ASSET_OPERATION_SKILL_LOADOUT_SET,
		&pb.AssetCommand{Body: &pb.AssetCommand_SkillLoadoutSet{SkillLoadoutSet: &pb.SkillLoadoutSet{EquippedSkillIds: bar}}})
}

func (v *env) switchTo(t *testing.T, req, manual string) *pb.AssetCommandResult {
	t.Helper()
	return v.run(t, req, pb.AssetOperation_ASSET_OPERATION_MANUAL_SWITCH,
		&pb.AssetCommand{Body: &pb.AssetCommand_ManualSwitch{ManualSwitch: &pb.ManualSwitch{ManualId: manual}}})
}

// saved reads the stored loadout through the world's reader.
func (v *env) saved(t *testing.T) loadout.Saved {
	t.Helper()
	s, err := loadout.NewReader(v.f.Pool, v.rules).Read(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func wantResult(t *testing.T, what string, r *pb.AssetCommandResult, code pb.ErrorCode) {
	t.Helper()
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		if r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Fatalf("%s: %v %v, want success", what, r.GetResult(), r.GetErrorCode())
		}
		return
	}
	if r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS || r.GetErrorCode() != code {
		t.Fatalf("%s: %v %v, want %v", what, r.GetResult(), r.GetErrorCode(), code)
	}
}

func wantBar(t *testing.T, what string, s loadout.Saved, want ...build.SkillID) {
	t.Helper()
	if !slices.Equal(s.Bar, want) {
		t.Fatalf("%s: bar %v, want %v", what, s.Bar, want)
	}
}
