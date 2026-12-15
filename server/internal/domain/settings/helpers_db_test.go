package settings_test

import (
	"context"
	"log/slog"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/settings"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests on a temporary schema (persist README §3) with the
// formal configuration and the asset executor as the game server wires
// them.

var t0 = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

const (
	acct  = int64(1)
	char  = int64(11) // qmj
	other = int64(12) // qmj, same account: "another device" reads the same account
	cfg   = "cfg-1"
)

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

func formalRules(t *testing.T) settings.Rules {
	t.Helper()
	r, err := settings.BindRules(formal(t))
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
	clk    *clock.Fake
	d      settings.Deps
	views  *settings.Views
	events *recorder
}

func newEnv(t *testing.T, d settings.Deps) *env {
	t.Helper()
	f := persisttest.New(t)
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, clk: clock.NewFake(t0), d: d, events: &recorder{reg: reg}}
	v.exec(t, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, acct, t0)
	for i, c := range []int64{char, other} {
		v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, $3, 'qmj', $4, '{}', $4, $5, $5)`,
			c, acct, i, "c"+string(rune('a'+i)), t0)
	}
	treg := tx.NewRegistry()
	if err := settings.Register(treg, d); err != nil {
		t.Fatal(err)
	}
	v.e, err = tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: treg, Clock: v.clk, IDs: id.NewSequence(50_000),
		ConfigHash: func() string { return cfg }, Log: slog.New(slog.DiscardHandler), Events: v.events,
		Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	v.views = settings.NewViews(emptyBase{}, f.Pool, d)
	return v
}

// emptyBase stands in for persist/assetview: it lists the kinds asked of it.
type emptyBase struct{}

func (emptyBase) ReadView(_ context.Context, _, _ int64, kinds []pb.AssetViewKind) (*pb.AssetViewSync, error) {
	return &pb.AssetViewSync{Full: true, KindsIncluded: append([]pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}, kinds...)}, nil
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

func expect(target string, version uint64) []*pb.ExpectedVersion {
	return []*pb.ExpectedVersion{{TargetId: target, Version: version}}
}

// writeSettings sends SETTINGS_WRITE from character c's session.
func (v *env) writeSettings(t *testing.T, req string, w *pb.SettingsWrite, ev []*pb.ExpectedVersion) *pb.AssetCommandResult {
	t.Helper()
	body := &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_SETTINGS_WRITE,
		ExpectedVersions: ev, Body: &pb.AssetCommand_SettingsWrite{SettingsWrite: w}}
	cmd, err := tx.FromProto(tx.ScopeAccount, acct, acct, body, v.clk.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd).Result
}

// writeHotbar sends HOTBAR_WRITE for character c.
func (v *env) writeHotbar(t *testing.T, c int64, req string, slots []*pb.HotbarSlot, ev []*pb.ExpectedVersion) *pb.AssetCommandResult {
	t.Helper()
	body := &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_HOTBAR_WRITE,
		ExpectedVersions: ev, Body: &pb.AssetCommand_HotbarWrite{HotbarWrite: &pb.HotbarWrite{Slots: slots}}}
	cmd, err := tx.FromProto(tx.ScopeCharacter, c, acct, body, v.clk.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd).Result
}

func (v *env) view(t *testing.T, c int64, kinds ...pb.AssetViewKind) *pb.AssetViewSync {
	t.Helper()
	got, err := v.views.ReadView(context.Background(), c, acct, kinds)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func wantResult(t *testing.T, what string, r *pb.AssetCommandResult, code pb.ErrorCode) {
	t.Helper()
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		if r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Errorf("%s: %v %v, want success", what, r.GetResult(), r.GetErrorCode())
		}
		return
	}
	if r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS || r.GetErrorCode() != code {
		t.Errorf("%s: %v %v, want %v", what, r.GetResult(), r.GetErrorCode(), code)
	}
}

func boolV(k string, b bool) *pb.SettingValue {
	return &pb.SettingValue{Key: k, Value: &pb.SettingValue_BoolValue{BoolValue: b}}
}

func intV(k string, n int64) *pb.SettingValue {
	return &pb.SettingValue{Key: k, Value: &pb.SettingValue_IntValue{IntValue: n}}
}

func strV(k, s string) *pb.SettingValue {
	return &pb.SettingValue{Key: k, Value: &pb.SettingValue_StringValue{StringValue: s}}
}

// valueOf finds key in a settings view.
func valueOf(v *pb.SettingsView, key string) *pb.SettingValue {
	for _, s := range v.GetValues() {
		if s.GetKey() == key {
			return s
		}
	}
	return nil
}
