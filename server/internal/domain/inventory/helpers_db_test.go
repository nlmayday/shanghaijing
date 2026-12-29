package inventory_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests of the bag handlers on a temporary schema (persist
// README §3): the executor, the handlers and the PostgreSQL stores as the
// game server wires them.

var t0 = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

const (
	acct   = int64(1)
	char   = int64(11)
	other  = int64(12) // a second character of the same account
	bag    = int64(101)
	quest  = int64(102)
	equip  = int64(103)
	wh     = int64(104)
	acctWH = int64(105)
	bag2   = int64(111)
	cfg    = "cfg-1"
)

var errInjected = errors.New("injected commit failure")

type env struct {
	f      *persisttest.Fixture
	e      *tx.Executor
	ids    *id.Sequence
	clk    *clock.Fake
	failAt bool // BeforeCommit fails the next commits while true
	events *recorder
	logs   *logBuffer // the executor's log lines (text handler)
}

// logBuffer is a goroutine-safe log sink for the executor.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// recorder keeps the events the executor emits after commits and checks
// each against the telemetry registry, as the production sink does.
type recorder struct {
	mu      sync.Mutex
	reg     *telemetry.Registry
	evs     []telemetry.Event
	refused map[string][]error // by event name
}

func (r *recorder) Emit(ev telemetry.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.reg.Validate(&ev); err != nil {
		r.refused[ev.Name] = append(r.refused[ev.Name], err)
	}
	r.evs = append(r.evs, ev)
	return nil
}

// named returns the recorded events of one name and their registry refusals.
func (r *recorder) named(name string) ([]telemetry.Event, []error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []telemetry.Event
	for _, ev := range r.evs {
		if ev.Name == name {
			out = append(out, ev)
		}
	}
	return out, append([]error(nil), r.refused[name]...)
}

// field finds one field of an event.
func field(ev telemetry.Event, key string) (telemetry.Field, bool) {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return telemetry.Field{}, false
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, testStacks{})
}

// newEnvWith is newEnv with the given template lookups (the formal
// item_templates for tests of real items).
func newEnvWith(t *testing.T, stacks inventory.StackTemplates, extra ...func(*tx.Registry) error) *env {
	t.Helper()
	return newEnvDeps(t, stacks, nil, extra...)
}

// newEnvDeps is newEnvWith with a hook adjusting the handlers' Deps (the
// refund stash, 总指挥 2026-12-30); nil changes nothing.
func newEnvDeps(t *testing.T, stacks inventory.StackTemplates, adjust func(*inventory.Deps),
	extra ...func(*tx.Registry) error) *env {
	t.Helper()
	f := persisttest.New(t)
	events, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, ids: id.NewSequence(50000), clk: clock.NewFake(t0), events: &recorder{reg: events, refused: map[string][]error{}},
		logs: &logBuffer{}}
	ctx := context.Background()
	v.exec(t, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, acct, t0)
	for i, c := range []int64{char, other} {
		v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, $3, 'qmj', $4, '{}', $4, $5, $5)`,
			c, acct, i, "c"+strconv.FormatInt(c, 10), t0)
	}
	cs := []assetinit.Container{{ID: bag, Kind: "BAG", Capacity: 10}, {ID: quest, Kind: "QUEST_BAG", Capacity: 5},
		{ID: equip, Kind: "EQUIPPED", Capacity: 8}, {ID: wh, Kind: "CHAR_WAREHOUSE", Capacity: 20},
		{ID: acctWH, Kind: "ACCOUNT_WAREHOUSE", Capacity: 10}}
	if _, err := assetinit.Insert(ctx, f.Pool, char, acct, cs, []assetinit.Wallet{{ID: 201, Currency: "spirit_stone"}}, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := assetinit.Insert(ctx, f.Pool, other, acct, []assetinit.Container{{ID: bag2, Kind: "BAG", Capacity: 10}}, nil, t0); err != nil {
		t.Fatal(err)
	}
	reg := tx.NewRegistry()
	d := inventory.Deps{Stacks: stacks, UnlockCooldown: unlockCooldown, Tests: accountdb.New(f.Pool),
		SortKeys: []string{"kind", "template_id", "binding", "source_class", "expires_at", "amount_desc"}}
	if adjust != nil {
		adjust(&d)
	}
	if err := inventory.Register(reg, d); err != nil {
		t.Fatal(err)
	}
	for _, x := range extra {
		if err := x(reg); err != nil {
			t.Fatal(err)
		}
	}
	e, err := tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: reg, Clock: v.clk, IDs: v.ids,
		ConfigHash: func() string { return cfg }, Log: slog.New(slog.NewTextHandler(v.logs, nil)), Events: v.events,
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
	v.e = e
	return v
}

// testStacks: stack limits by template for the tests (item_templates
// stack_limit_count in production).
type testStacks struct{}

func (testStacks) StackLimit(template string) (int64, bool) {
	switch template {
	case "mat_a", "mat_b", "mat_c", "keep":
		return 999, true
	case "pill", "pill_closed":
		return 99, true
	case "quest_x":
		return 999, true
	}
	return 0, false
}

// keep is a material that may not be discarded; pill_closed a consumable
// whose use is not open yet (P2-A16).
func (testStacks) Droppable(template string) bool {
	switch template {
	case "mat_a", "mat_b", "mat_c", "pill", "pill_closed":
		return true
	}
	return false
}

func (testStacks) UseClosed(template string) bool {
	switch template {
	case "mat_a", "mat_b", "mat_c", "pill", "keep", "quest_x":
		return false
	}
	return true
}

// UseKind: no test template is a channelled transfer (the formal
// item_templates cover the return talisman).
func (testStacks) UseKind(string) string { return "" }

func (testStacks) Category(template string) (string, bool) {
	switch template {
	case "mat_a", "mat_b", "mat_c", "keep":
		return "MATERIAL", true
	case "pill", "pill_closed":
		return "CONSUMABLE", true
	case "quest_x":
		return "QUEST_ITEM", true
	}
	return "", false
}

func (v *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := v.f.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
}

// stack inserts a stack into a character container slot.
func (v *env) stack(t *testing.T, itemID, container int64, kind string, slot int, template string, amount int64) {
	t.Helper()
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES ($1, 'STACK', $2, $3, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $4, $5, $6, $7, $8, $8)`,
		itemID, template, amount, container, kind, slot, char, t0)
}

func (v *env) int(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := v.f.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return n
}

func (v *env) slot(t *testing.T, item int64) int64 {
	t.Helper()
	return v.int(t, `SELECT coalesce(slot, -1) FROM items WHERE item_id = $1`, item)
}

func (v *env) version(t *testing.T, item int64) int64 {
	t.Helper()
	return v.int(t, `SELECT version FROM items WHERE item_id = $1`, item)
}

func ids(items ...int64) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = strconv.FormatInt(it, 10)
	}
	return out
}

// run executes one command of the character (or the given actor).
func (v *env) run(t *testing.T, c *pb.AssetCommand) tx.Reply {
	t.Helper()
	cmd, err := tx.FromProto(tx.ScopeCharacter, char, acct, c, t0, 1)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd)
}

func move(req string, item int64, kind pb.ContainerKind, slot uint32, extra ...int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE,
		TargetIds: ids(append([]int64{item}, extra...)...), Body: &pb.AssetCommand_ItemMove{ItemMove: &pb.ItemMove{
			ItemId: strconv.FormatInt(item, 10), ToContainer: kind, ToSlot: slot}}}
}

func split(req string, item, amount int64, slot uint32) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_STACK_SPLIT,
		TargetIds: ids(item), Body: &pb.AssetCommand_StackSplit{StackSplit: &pb.StackSplit{
			StackId: strconv.FormatInt(item, 10), Amount: amount, ToContainer: pb.ContainerKind_CONTAINER_KIND_BAG, ToSlot: slot}}}
}

func sortCmd(req string, kind pb.ContainerKind, expected ...*pb.ExpectedVersion) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_CONTAINER_SORT,
		ExpectedVersions: expected, Body: &pb.AssetCommand_ContainerSort{ContainerSort: &pb.ContainerSort{Container: kind}}}
}

func wantResult(t *testing.T, rep tx.Reply, want pb.AssetResult, code pb.ErrorCode) {
	t.Helper()
	r := rep.Result
	if r.GetResult() != want || r.GetErrorCode() != code {
		t.Fatalf("result %s %s, want %s %s", r.GetResult(), r.GetErrorCode(), want, code)
	}
}

// slotOf finds an item's slot in the result's container views.
func slotOf(res *pb.AssetCommandResult, kind pb.ContainerKind, item int64) (uint32, bool) {
	for _, c := range res.GetViews().GetContainers() {
		if c.GetKind() != kind {
			continue
		}
		for _, s := range c.GetSlots() {
			if s.GetItemId() == strconv.FormatInt(item, 10) {
				return s.GetSlot(), true
			}
		}
	}
	return 0, false
}
