package tutorial_test

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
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

// Integration tests of the tutorial (P2-B15) on a temporary schema with
// the formal configuration, through the asset executor as the game server
// wires it (reward, tutorial and pickup handlers on one registry, and the
// ground drop service the tutorial weapon's drop expires through, ISS-331).

const (
	acct   = int64(1)
	acct2  = int64(2)
	char1  = int64(11) // qmj, first character of acct
	char2  = int64(12) // zyw, second character of acct
	char3  = int64(13) // qmj, the only character of acct2
	cfg    = "cfg-1"
	weapon = "weapon"
)

// overlay adds rows to the formal configuration (MQ101's test bundle).
type overlay struct {
	*gamedata.Snapshot
	extra map[string][]map[string]any
}

func (o overlay) ActiveRows(table string) []map[string]any {
	return append(o.Snapshot.ActiveRows(table), o.extra[table]...)
}

// mq101Bundle is a QR-E node 1 bundle with the class weapon (25§3 MQ101).
func mq101Bundle(t *testing.T, b bind.Bundle) map[string]any {
	t.Helper()
	r, err := econ.QuestPackageReward(b.Econ.Params, build.Node(1), econ.QuestPackageID("QR-E"))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"id": "rb_mq101", "display_name_key": "loc.quest.reward.rb_mq101", "content_version": int64(1),
		"package_id": "QR-E", "node": int64(1), "cultivation_new": r.Cultivation, "spirit_stone_new": r.SpiritStone,
		"item_grants": []any{}, "entitlements": []any{}, "budget_id": "BUD-QUEST/CULT-QUEST", "source_class": "QUEST",
		"equipment_grants": []any{map[string]any{"slot_id": weapon, "class_rule": "CLASS_WEAPON", "binding": "CHARACTER",
			"first_only": true, "tutorial_gen": map[string]any{"node": int64(1), "quality_id": "ling",
				"aptitude_bps": int64(10000), "affix_count": int64(1), "affix_tier": int64(1)}}}}
}

type questsFake struct{}

func (questsFake) SubmitNPC(id string) (string, bool) { return "", id == "mq101" }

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
	svc    *tutorial.Service
	loot   *loot.Service
	rules  reward.Rules
	events *recorder
	clk    *clock.Fake
}

func newEnv(t *testing.T, bagCap int) *env {
	t.Helper()
	snap := formal(t)
	b := bind.Bind(snap)
	if !b.Econ.OK() || !b.Item.OK() || !b.Realm.OK() {
		t.Fatal(b.Econ.Err, b.Item.Err, b.Realm.Err)
	}
	src := overlay{Snapshot: snap, extra: map[string][]map[string]any{reward.BundlesTable: {mq101Bundle(t, b)}}}
	rr, err := reward.BindRules(src, b.Econ.Params, b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	f := persisttest.New(t)
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, rules: rr, events: &recorder{reg: reg}, clk: clock.NewFake(t0)}
	v.seed(t, bagCap)
	v.wire(t, snap, b)
	t.Cleanup(func() {
		for _, err := range v.events.refused {
			t.Errorf("event refused by the registry: %v", err)
		}
	})
	return v
}

func (v *env) wire(t *testing.T, snap *gamedata.Snapshot, b bind.Bundle) {
	t.Helper()
	ids := id.NewSequence(80_000)
	cur, err := wallet.CurrenciesFromRows(snap.ActiveRows("eco/currencies"))
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := wallet.NewLedger(wallet.Deps{Store: walletdb.New(v.f.Pool), Clock: v.clk, IDs: ids, Currencies: cur,
		TestAccounts: accountdb.New(v.f.Pool), Events: v.events})
	if err != nil {
		t.Fatal(err)
	}
	realmRules, err := realm.BindRules(snap, b.Realm.Params, "test")
	if err != nil {
		t.Fatal(err)
	}
	rd := reward.Deps{Rules: func() reward.Rules { return v.rules }, Quests: questsFake{}, Ledger: ledger,
		Cultivator: realmRules, Tests: accountdb.New(v.f.Pool)}
	treg := tx.NewRegistry()
	if err := reward.Register(treg, rd); err != nil {
		t.Fatal(err)
	}
	granter, err := reward.NewGranter(rd)
	if err != nil {
		t.Fatal(err)
	}
	tr := rules(t)
	if err := tutorial.Register(treg, tutorial.AssetDeps{Rules: func() tutorial.Rules { return tr }, Grants: granter}); err != nil {
		t.Fatal(err)
	}
	if err := loot.Register(treg, inventory.BindTemplates(snap), granter); err != nil {
		t.Fatal(err)
	}
	v.e, err = tx.NewExecutor(tx.Deps{Store: requestdb.New(v.f.Pool), Registry: treg, Clock: v.clk, IDs: ids,
		ConfigHash: func() string { return cfg }, Log: slog.New(slog.DiscardHandler), Events: v.events,
		Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	v.svc, err = tutorial.NewService(tutorial.Deps{Pool: v.f.Pool, Rules: func() tutorial.Rules { return tr },
		Previews: v.rules.Preview, Exec: v.e, Clock: v.clk, Events: v.events})
	if err != nil {
		t.Fatal(err)
	}
	v.loot, err = loot.New(loot.Deps{Pool: v.f.Pool, Exec: v.e, Accounts: itemdb.New(v.f.Pool), Ledger: ledger,
		Tests: accountdb.New(v.f.Pool), Catalog: noKills{}, Clock: v.clk, IDs: ids, Events: v.events,
		Log: slog.New(slog.DiscardHandler), CommitTimeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
}

// noKills refuses every kill plan: these tests settle no kills.
type noKills struct{}

func (noKills) CheckPlan(lootplan.Plan) error { return loot.ErrNotAllowed }

func (v *env) seed(t *testing.T, bagCap int) {
	t.Helper()
	for _, a := range []int64{acct, acct2} {
		v.exec(t, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, a, t0)
	}
	for i, c := range []struct {
		id, account int64
		class       string
	}{{char1, acct, "qmj"}, {char2, acct, "zyw"}, {char3, acct2, "qmj"}} {
		v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, '{}', $5, $6, $6)`,
			c.id, c.account, i, c.class, "c"+strconv.Itoa(i), t0)
		if _, err := assetinit.Insert(context.Background(), v.f.Pool, c.id, c.account, []assetinit.Container{
			{ID: c.id*10 + 1, Kind: "BAG", Capacity: bagCap}, {ID: c.id*10 + 2, Kind: "QUEST_BAG", Capacity: 10},
			{ID: c.id*10 + 3, Kind: "EQUIPPED", Capacity: 12}}, nil, t0); err != nil {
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

// fillBag fills every slot of c's bag with unrelated one-piece stacks.
func (v *env) fillBag(t *testing.T, c int64, capacity int) {
	t.Helper()
	for s := range capacity {
		v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
			container_id, container_kind, slot, owner_character_id, created_at, updated_at)
			VALUES ($1, 'STACK', 'item_mp_potion_t1', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $2, 'BAG', $3, $4, $5, $5)`,
			c*1000+int64(s), c*10+1, s, c, t0)
	}
}

// weapons counts c's equipment of slot weapon by location.
func (v *env) weapons(t *testing.T, c int64, loc string) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM items i JOIN equipment_instances e ON e.item_id = i.item_id
		WHERE i.owner_character_id = $1 AND e.slot_id = 'weapon' AND i.location = $2`, c, loc)
}

func (v *env) enter(t *testing.T, c, a int64) tutorial.State {
	t.Helper()
	st, err := v.svc.Enter(context.Background(), c, a)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func (v *env) record(t *testing.T, c, a int64, f tutorial.Fact) (tutorial.State, bool) {
	t.Helper()
	st, changed, err := v.svc.Record(context.Background(), c, a, f)
	if err != nil {
		t.Fatal(err)
	}
	return st, changed
}

func (v *env) command(t *testing.T, c, a int64, req string, kind pb.TutorialCommandKind, flow string) *pb.TutorialCommandReceipt {
	t.Helper()
	r, _, err := v.svc.Command(context.Background(), c, a, req, kind, flow)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// forcedFacts are the facts that complete the five forced steps in order.
var forcedFacts = []tutorial.Fact{
	{Kind: tutorial.EnterRadius, Ref: "lm_qh_waystone"}, {Kind: tutorial.LegalKill, Ref: "m101_tut"},
	{Kind: tutorial.EquipSuccess}, {Kind: tutorial.LegalKill, Ref: "m101_tut", SkillHit: true},
	{Kind: tutorial.SubmitDialogue, Ref: "npc_qh_01"},
}

func (v *env) completeForced(t *testing.T, c, a int64) {
	t.Helper()
	v.enter(t, c, a)
	for _, f := range forcedFacts {
		if _, changed := v.record(t, c, a, f); !changed {
			t.Fatalf("fact %+v did not advance", f)
		}
	}
}

func (v *env) skipAll(t *testing.T, c, a int64, req string) *pb.AssetCommandResult {
	t.Helper()
	cmd, err := tx.FromProto(tx.ScopeCharacter, c, a, &pb.AssetCommand{RequestId: req,
		Operation: pb.AssetOperation_ASSET_OPERATION_TUTORIAL_SKIP,
		Body:      &pb.AssetCommand_TutorialSkip{TutorialSkip: &pb.TutorialSkip{FlowId: "tut_forced"}}}, t0, 1)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd).Result
}

func (v *env) submitMQ101(t *testing.T, c, a int64) *pb.AssetCommandResult {
	t.Helper()
	ctx := context.Background()
	snapshot, err := v.rules.RewardSnapshot("rb_mq101")
	if err != nil {
		t.Fatal(err)
	}
	in := questdb.Instance{ID: 500 + c, Character: c, QuestID: "mq101", QuestType: "MAIN", TitleKey: "loc.q",
		State: "ACTIVE", QuestVersion: "mq101@1", ObjectiveVersion: "o@1", RewardVersion: "rb_mq101@1",
		RewardBundleID: "rb_mq101", RewardSnapshot: snapshot, Attempt: 1, AcceptRequestID: "acc-mq101"}
	if err := questdb.InsertInstance(ctx, v.f.Pool, in, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := questdb.SetState(ctx, v.f.Pool, in.ID, "ACTIVE", "COMPLETABLE", t0); err != nil {
		t.Fatal(err)
	}
	cmd, err := tx.FromProto(tx.ScopeCharacter, c, a, &pb.AssetCommand{RequestId: "sub-mq101",
		Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT,
		Body:      &pb.AssetCommand_QuestSubmit{QuestSubmit: &pb.QuestSubmit{QuestId: "mq101"}}}, t0, 1)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(ctx, cmd).Result
}

func ok(t *testing.T, r *pb.AssetCommandResult) {
	t.Helper()
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("result %s %s, want SUCCESS", r.GetResult(), r.GetErrorCode())
	}
}
