package reward_test

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests of quest reward granting and the reward stash
// (P2-B14) on a temporary schema with the formal configuration plus test
// bundles, through the asset executor as the game server wires it.

var t0 = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

const (
	acct   = int64(1)
	char   = int64(11)
	other  = int64(12) // zyw
	cfg    = "cfg-1"
	potion = "item_hp_potion_t1"
	mat    = "mat_ref_lq"
)

var errInjected = errors.New("injected commit failure")

var (
	cfgOnce sync.Once
	cfgSnap *gamedata.Snapshot
	cfgErr  error
)

func formal(t *testing.T) (*gamedata.Snapshot, bind.Bundle) {
	t.Helper()
	cfgOnce.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			cfgErr = err
			return
		}
		cfgSnap, cfgErr = (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(t0)}).Load(filepath.Join(data, "config"))
	})
	if cfgErr != nil {
		t.Fatal(cfgErr)
	}
	b := bind.Bind(cfgSnap)
	if !b.Econ.OK() || !b.Item.OK() || !b.Realm.OK() {
		t.Fatal(b.Econ.Err, b.Item.Err, b.Realm.Err)
	}
	return cfgSnap, b
}

// overlay is the formal configuration with extra rows (the test bundles)
// and without the rows whose id omit lists for their table (a template
// taken off line).
type overlay struct {
	*gamedata.Snapshot
	extra map[string][]map[string]any
	omit  map[string]string
	// testOnly drops a table's formal rows, keeping only extra: a test
	// that takes a template offline must not bind formal rows that grant it.
	testOnly map[string]bool
}

func (o overlay) ActiveRows(table string) []map[string]any {
	var out []map[string]any
	for _, row := range o.Snapshot.ActiveRows(table) {
		if o.testOnly[table] {
			break
		}
		if id, ok := o.omit[table]; ok && row["id"] == id {
			continue
		}
		out = append(out, row)
	}
	return append(out, o.extra[table]...)
}

// pkg is the formula's package reward at node 1.
func pkg(t *testing.T, id string) econ.PackageReward {
	t.Helper()
	_, b := formal(t)
	r, err := econ.QuestPackageReward(b.Econ.Params, build.Node(1), econ.QuestPackageID(id))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// bundleRow is a test bundle of a main-quest package at node 1 with the
// formula's amounts.
func bundleRow(t *testing.T, id, pkgID string, extra map[string]any) map[string]any {
	t.Helper()
	r := pkg(t, pkgID)
	row := map[string]any{"id": id, "display_name_key": "loc.quest.reward." + id, "content_version": int64(1),
		"package_id": pkgID, "node": int64(1), "cultivation_new": r.Cultivation, "spirit_stone_new": r.SpiritStone,
		"item_grants": []any{}, "equipment_grants": []any{}, "entitlements": []any{},
		"budget_id": "BUD-QUEST/CULT-QUEST", "source_class": "QUEST"}
	for k, v := range extra {
		row[k] = v
	}
	return row
}

func potions(n int64) map[string]any {
	return map[string]any{"item_grants": []any{map[string]any{"item_id": potion, "amount": n, "binding": "UNBOUND",
		"delivery": "DIRECT"}}}
}

// testBundles: rb_l, rb_s, rb_e (with the class weapon and a codex
// entitlement), rb_f, rb_pot (QR-L with 3 potions).
func testBundles(t *testing.T) []map[string]any {
	weapon := map[string]any{"equipment_grants": []any{map[string]any{"slot_id": "weapon", "class_rule": "CLASS_WEAPON",
		"binding": "CHARACTER", "first_only": true, "tutorial_gen": map[string]any{"node": int64(1), "quality_id": "ling",
			"aptitude_bps": int64(10000), "affix_count": int64(1), "affix_tier": int64(1)}}},
		"entitlements": []any{map[string]any{"entitlement_kind": "CODEX", "entitlement_ref": "codex_mq101"}}}
	return []map[string]any{bundleRow(t, "rb_l", "QR-L", nil), bundleRow(t, "rb_s", "QR-S", nil),
		bundleRow(t, "rb_e", "QR-E", weapon), bundleRow(t, "rb_f", "QR-F", nil),
		bundleRow(t, "rb_pot", "QR-L", potions(3))}
}

func bindRules(t *testing.T, rows []map[string]any) (reward.Rules, error) {
	t.Helper()
	snap, b := formal(t)
	return reward.BindRules(overlay{Snapshot: snap, extra: map[string][]map[string]any{reward.BundlesTable: rows}},
		b.Econ.Params, b.Item.Params)
}

// quests: q_* quests have no submit NPC except q_npc.
type quests map[string]string

func (q quests) SubmitNPC(id string) (string, bool) {
	npc, ok := q[id]
	return npc, ok
}

var testQuests = quests{"q_l": "", "q_s": "", "q_e": "", "q_f": "", "q_pot": "", "q_l2": "", "q_npc": "npc_lu"}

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
	deps   reward.Deps
	rules  reward.Rules
	events *recorder
	fail   int // commits to fail before letting them through
	mu     sync.Mutex
	npc    string
}

const (
	bag    = int64(101)
	qbag   = int64(102)
	bag2   = int64(201)
	qbag2  = int64(202)
	capBag = 20
)

func newEnv(t *testing.T, bagCap int) *env {
	t.Helper()
	snap, b := formal(t)
	rules, err := bindRules(t, testBundles(t))
	if err != nil {
		t.Fatal(err)
	}
	f := persisttest.New(t)
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, rules: rules, events: &recorder{reg: reg}}
	v.seed(t, bagCap)
	clk, ids := clock.NewFake(t0), id.NewSequence(80_000)
	cur, err := wallet.CurrenciesFromRows(snap.ActiveRows("eco/currencies"))
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := wallet.NewLedger(wallet.Deps{Store: walletdb.New(f.Pool), Clock: clk, IDs: ids, Currencies: cur,
		TestAccounts: accountdb.New(f.Pool), Events: v.events})
	if err != nil {
		t.Fatal(err)
	}
	rr, err := realm.BindRules(snap, b.Realm.Params, "test")
	if err != nil {
		t.Fatal(err)
	}
	v.deps = reward.Deps{Rules: func() reward.Rules { return v.rules }, Quests: testQuests, Ledger: ledger,
		Cultivator: rr, Tests: accountdb.New(f.Pool)}
	treg := tx.NewRegistry()
	if err := reward.Register(treg, v.deps); err != nil {
		t.Fatal(err)
	}
	v.e, err = tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: treg, Clock: clk, IDs: ids,
		ConfigHash: func() string { return cfg }, Log: slog.New(testLog{t}), Events: v.events,
		BeforeCommit: v.beforeCommit, Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, err := range v.events.refused {
			t.Errorf("event refused by the registry: %v", err)
		}
	})
	return v
}

// testLog writes the executor's warnings and errors to the test log.
type testLog struct{ t *testing.T }

func (l testLog) Enabled(_ context.Context, lv slog.Level) bool { return lv >= slog.LevelWarn }

func (l testLog) Handle(_ context.Context, r slog.Record) error {
	msg := r.Message
	r.Attrs(func(a slog.Attr) bool {
		msg += " " + a.String()
		return true
	})
	l.t.Log(msg)
	return nil
}

func (l testLog) WithAttrs([]slog.Attr) slog.Handler { return l }

func (l testLog) WithGroup(string) slog.Handler { return l }

func (v *env) beforeCommit(context.Context, tx.Command) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.fail > 0 {
		v.fail--
		return errInjected
	}
	return nil
}

func (v *env) seed(t *testing.T, bagCap int) {
	t.Helper()
	v.exec(t, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, acct, t0)
	for i, c := range []struct {
		id         int64
		class      string
		bag, quest int64
	}{{char, "qmj", bag, qbag}, {other, "zyw", bag2, qbag2}} {
		v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, '{}', $5, $6, $6)`,
			c.id, acct, i, c.class, "c"+strconv.Itoa(i), t0)
		if _, err := assetinit.Insert(context.Background(), v.f.Pool, c.id, acct, []assetinit.Container{
			{ID: c.bag, Kind: "BAG", Capacity: bagCap}, {ID: c.quest, Kind: "QUEST_BAG", Capacity: 10}}, nil, t0); err != nil {
			t.Fatal(err)
		}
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

func (v *env) str(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := v.f.Pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return s
}

// completable writes a COMPLETABLE quest instance of c accepted under the
// current rules (the snapshot the accept path freezes).
func (v *env) completable(t *testing.T, c, instanceID int64, questID, bundle string) {
	t.Helper()
	snapshot, err := v.rules.RewardSnapshot(bundle)
	if err != nil {
		t.Fatal(err)
	}
	v.completableWith(t, c, instanceID, questID, bundle, snapshot)
}

// completableWith writes a COMPLETABLE quest instance of c with the given
// reward snapshot.
func (v *env) completableWith(t *testing.T, c, instanceID int64, questID, bundle string, snapshot []byte) {
	t.Helper()
	ctx := context.Background()
	in := questdb.Instance{ID: instanceID, Character: c, QuestID: questID, QuestType: "MAIN", TitleKey: "loc.q",
		State: "ACTIVE", QuestVersion: questID + "@1", ObjectiveVersion: "o@1", RewardVersion: bundle + "@1",
		RewardBundleID: bundle, RewardSnapshot: snapshot, Attempt: 1,
		AcceptRequestID: "acc-" + strconv.FormatInt(instanceID, 10)}
	if err := questdb.InsertInstance(ctx, v.f.Pool, in, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := questdb.SetState(ctx, v.f.Pool, instanceID, "ACTIVE", "COMPLETABLE", t0); err != nil {
		t.Fatal(err)
	}
}

func (v *env) run(t *testing.T, c int64, body *pb.AssetCommand) *pb.AssetCommandResult {
	t.Helper()
	cmd, err := tx.FromProto(tx.ScopeCharacter, c, acct, body, t0, 1)
	if err != nil {
		t.Fatal(err)
	}
	cmd.NPC = v.npc
	return v.e.Execute(context.Background(), cmd).Result
}

func (v *env) submit(t *testing.T, c int64, req, questID string) *pb.AssetCommandResult {
	t.Helper()
	return v.run(t, c, &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT,
		Body: &pb.AssetCommand_QuestSubmit{QuestSubmit: &pb.QuestSubmit{QuestId: questID, NpcEntityId: 7}}})
}

func (v *env) take(t *testing.T, c int64, req string, ids ...int64) *pb.AssetCommandResult {
	t.Helper()
	s := make([]string, len(ids))
	for i, x := range ids {
		s[i] = strconv.FormatInt(x, 10)
	}
	return v.run(t, c, &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_PENDING_CLAIM_TAKE,
		Body: &pb.AssetCommand_PendingClaimTake{PendingClaimTake: &pb.PendingClaimTake{PendingClaimIds: s}}})
}

func want(t *testing.T, r *pb.AssetCommandResult, res pb.AssetResult, code pb.ErrorCode) {
	t.Helper()
	if r.GetResult() != res || r.GetErrorCode() != code {
		t.Fatalf("result %s %s, want %s %s", r.GetResult(), r.GetErrorCode(), res, code)
	}
}

func ok(t *testing.T, r *pb.AssetCommandResult) {
	t.Helper()
	want(t, r, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
}

// fillBag fills the bag of c (container id) with one-piece unrelated
// stacks from slot from to capacity-1.
func (v *env) fillBag(t *testing.T, c, container int64, from, capacity int) {
	t.Helper()
	for s := from; s < capacity; s++ {
		v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
			container_id, container_kind, slot, owner_character_id, created_at, updated_at)
			VALUES ($1, 'STACK', 'item_mp_potion_t1', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $2, 'BAG', $3, $4, $5, $5)`,
			int64(9000+s)+container*100, container, s, c, t0)
	}
}

// stone is the character's spirit stone balance (0 without a wallet).
func (v *env) stone(t *testing.T, c int64) int64 {
	t.Helper()
	return v.int(t, `SELECT coalesce(sum(balance), 0) FROM wallets WHERE owner_character_id = $1
		AND currency_id = 'spirit_stone'`, c)
}

func (v *env) cultivation(t *testing.T, c int64) int64 {
	t.Helper()
	return v.int(t, `SELECT coalesce(sum(amount), 0) FROM cultivation_entries WHERE character_id = $1`, c)
}

func (v *env) pieces(t *testing.T, c int64, template, loc string) int64 {
	t.Helper()
	return v.int(t, `SELECT coalesce(sum(amount), 0) FROM items WHERE owner_character_id = $1 AND template_id = $2
		AND location = $3`, c, template, loc)
}
