package gmgrant_test

import (
	"context"
	"log/slog"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/gmgrant"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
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
	"github.com/nlmayday/shanghaijing/server/internal/rules/item/itemtest"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests of the GM grant on a temporary schema (persist README
// §3): the executor, the handler and the PostgreSQL stores as the game server
// wires them.

var t0 = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

const (
	acct = int64(1)
	char = int64(11)
	bag  = int64(101)
)

type events struct {
	mu  sync.Mutex
	evs []telemetry.Event
}

func (e *events) Emit(ev telemetry.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.evs = append(e.evs, ev)
	return nil
}

type env struct {
	f   *persisttest.Fixture
	e   *tx.Executor
	evs *events
}

// newEnv builds a character with a bag of bagCap slots; test is the
// account's is_test mark.
func newEnv(t *testing.T, test bool, bagCap int) *env {
	t.Helper()
	f := persisttest.New(t)
	v := &env{f: f, evs: &events{}}
	ctx := context.Background()
	v.exec(t, `INSERT INTO accounts (account_id, is_test, created_at, updated_at) VALUES ($1, $2, $3, $3)`, acct, test, t0)
	v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
		create_request_id, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', 'c11', '{}', 'c11', $3, $3)`, char, acct, t0)
	if _, err := assetinit.Insert(ctx, f.Pool, char, acct, []assetinit.Container{{ID: bag, Kind: "BAG", Capacity: bagCap},
		{ID: 102, Kind: "QUEST_BAG", Capacity: 5}}, nil, t0); err != nil {
		t.Fatal(err)
	}
	p := itemtest.Load(t, "../../rules")
	reg := tx.NewRegistry()
	tpl := gmgrant.NewTemplates(map[string]gmgrant.StackTemplate{
		"mat_a":   {Limit: 999, Container: "BAG", NameKey: "loc.item.mat_a.name", IconAssetID: "ICON_MAT_A"},
		"pill":    {Limit: 99, Container: "BAG", NameKey: "loc.item.pill.name"},
		"token":   {Limit: 1, Container: "BAG", Bound: true, NameKey: "loc.item.token.name"},
		"q_scrap": {Limit: 999, Container: "QUEST", NameKey: "loc.item.q_scrap.name"},
	}, map[string]string{"eq-lq-wpn-qm": "loc.item.eq-lq-wpn-qm.name", "eq-lq-ring": "loc.item.eq-lq-ring.name"}).
		WithEquipmentIcons(map[string]string{"eq-lq-wpn-qm": "ICON_WPN_QM"}).WithDropOnly("xian", "shen").
		WithSouls("qiongqi")
	clk, ids := clock.NewFake(t0), id.NewSequence(70000)
	ledger, cult := walletAndRealm(t, f, clk, ids, v.evs)
	if err := gmgrant.Register(reg, gmgrant.Deps{Templates: tpl, Item: &p, Tests: accountdb.New(f.Pool),
		Ledger: ledger, Cultivator: cult}); err != nil {
		t.Fatal(err)
	}
	e, err := tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: reg, Clock: clk,
		IDs: ids, ConfigHash: func() string { return "cfg-1" }, Events: v.evs,
		Log: slog.New(slog.DiscardHandler), Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	v.e = e
	return v
}

var (
	cfgOnce sync.Once
	cfgSnap *gamedata.Snapshot
	cfgErr  error
)

// walletAndRealm binds the wallet ledger and the realm credit path from the
// formal configuration (P2-D09: currencies and cultivation of a grant).
func walletAndRealm(t *testing.T, f *persisttest.Fixture, clk clock.Clock, ids id.Generator, evs telemetry.Emitter) (*wallet.Ledger, realm.Rules) {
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
	if !b.Realm.OK() {
		t.Fatal(b.Realm.Err)
	}
	cur, err := wallet.CurrenciesFromRows(cfgSnap.ActiveRows("eco/currencies"))
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := wallet.NewLedger(wallet.Deps{Store: walletdb.New(f.Pool), Clock: clk, IDs: ids, Currencies: cur,
		TestAccounts: accountdb.New(f.Pool), Events: evs})
	if err != nil {
		t.Fatal(err)
	}
	rr, err := realm.BindRules(cfgSnap, b.Realm.Params, "test")
	if err != nil {
		t.Fatal(err)
	}
	return ledger, rr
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

// natural puts a natural stack into a bag slot.
func (v *env) natural(t *testing.T, itemID int64, slot int) {
	t.Helper()
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES ($1, 'STACK', 'mat_a', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $2, 'BAG', $3, $4, $5, $5)`,
		itemID, bag, slot, char, t0)
}

func (v *env) grant(t *testing.T, req *pb.GrantTestItemsRequest) tx.Reply {
	t.Helper()
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_GM_GRANT,
		req.GetRequestId(), req, t0)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd)
}

func want(t *testing.T, rep tx.Reply, r pb.AssetResult, code pb.ErrorCode) {
	t.Helper()
	if rep.Result.GetResult() != r || rep.Result.GetErrorCode() != code {
		t.Fatalf("result %s %s, want %s %s", rep.Result.GetResult(), rep.Result.GetErrorCode(), r, code)
	}
}

func slotP(v uint32) *uint32 { return &v }
func aptP(v int64) *int64    { return &v }

// mixed is three kinds of stacks and two equipment pieces for one character.
func mixed(req string) *pb.GrantTestItemsRequest {
	return &pb.GrantTestItemsRequest{CharacterId: strconv.FormatInt(char, 10), RequestId: req,
		Stacks: []*pb.GrantStackSpec{
			{TemplateId: "mat_a", Amount: 2500},
			{TemplateId: "pill", Amount: 5, Slot: slotP(7), Bound: true},
			{TemplateId: "token", Amount: 2},
		},
		Equipment: []*pb.GrantEquipmentSpec{
			{TemplateId: "eq-lq-wpn-qm", QualityId: "ling"},
			{TemplateId: "eq-lq-ring", QualityId: "bao", AptitudeMicro: aptP(1_000_000),
				Affixes: []*pb.GrantAffixSpec{{AffixId: "aff_crit", Tier: 2}}, Slot: slotP(9)},
		}}
}

// P2-S06: on a test account one grant creates every pile and piece in one
// transaction: source class TEST and test-marked, stack limits respected,
// requested slots honoured, a CREATED ledger row and asset.instance.created
// per instance, equipment generation input stored; a resend replays.
func TestGMGrantStacksAndEquipmentOnTestAccount(t *testing.T) {
	v := newEnv(t, true, 20)
	rep := v.grant(t, mixed("g1"))
	want(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	// mat_a 2500 → 999 + 999 + 502; pill 5; token 2 → 1 + 1; two equipment pieces.
	if n := v.int(t, `SELECT count(*) FROM items WHERE owner_character_id = $1 AND location = 'BAG'`, char); n != 8 {
		t.Fatalf("%d items in the bag, want 8", n)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE source_class = 'TEST' AND test_marked`); n != 8 {
		t.Errorf("%d test-marked TEST items, want 8", n)
	}
	if n := v.int(t, `SELECT coalesce(sum(amount), 0) FROM items WHERE template_id = 'mat_a'`); n != 2500 {
		t.Errorf("mat_a total %d", n)
	}
	if n := v.int(t, `SELECT max(amount) FROM items WHERE template_id = 'mat_a'`); n != 999 {
		t.Errorf("mat_a largest pile %d", n)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = 'pill' AND slot = 7 AND binding = 'CHARACTER'
		AND bound_owner_id = $1`, char); n != 1 {
		t.Error("pill not bound at slot 7")
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = 'token' AND binding = 'CHARACTER'`); n != 2 {
		t.Errorf("bound-on-acquire template: %d bound piles", n)
	}
	if n := v.int(t, `SELECT count(*) FROM items i JOIN equipment_instances e USING (item_id)
		WHERE i.template_id = 'eq-lq-ring' AND i.slot = 9 AND e.quality_id = 'bao' AND e.aptitude_micro = 1000000`); n != 1 {
		t.Error("ring not at slot 9 with the given quality and aptitude")
	}
	if n := v.int(t, `SELECT count(*) FROM equipment_instances`); n != 2 {
		t.Errorf("%d equipment rows", n)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE event_type = 'CREATED' AND request_id = 'g1'
		AND business_type = 'GM_GRANT'`); n != 8 {
		t.Errorf("%d CREATED ledger rows", n)
	}
	created := 0
	for _, ev := range v.evs.evs {
		if ev.Name == instance.EventCreated {
			created++
			if !ev.TestMarked {
				t.Error("asset.instance.created not test-marked")
			}
		}
	}
	if created != 8 || len(rep.Result.GetGrants()) != 5 || len(rep.Result.GetViews().GetContainers()) == 0 {
		t.Errorf("%d created events, %d grants, views %v", created, len(rep.Result.GetGrants()), rep.Result.GetViews())
	}
	// Each grant line carries its template's configured icon; a template
	// without one (pill, the ring) leaves it empty.
	icons := map[string]string{}
	for _, g := range rep.Result.GetGrants() {
		icons[g.GetRefId()] = g.GetIconAssetId()
	}
	if icons["mat_a"] != "ICON_MAT_A" || icons["eq-lq-wpn-qm"] != "ICON_WPN_QM" || icons["pill"] != "" || icons["eq-lq-ring"] != "" {
		t.Errorf("grant line icons %v", icons)
	}
	again := v.grant(t, mixed("g1"))
	if !again.Replayed || v.int(t, `SELECT count(*) FROM items`) != 8 {
		t.Errorf("resend: replayed %v", again.Replayed)
	}
}

// P2-B17: a character of a non-test account gets nothing; the refusal is the
// request's stored result.
func TestGMGrantRefusedForNonTestAccount(t *testing.T) {
	v := newEnv(t, false, 20)
	want(t, v.grant(t, mixed("g1")), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT)
	if n := v.int(t, `SELECT count(*) FROM items`); n != 0 {
		t.Errorf("%d items created", n)
	}
	if again := v.grant(t, mixed("g1")); !again.Replayed {
		t.Error("refusal not stored")
	}
}

// A grant that does not fit is refused whole: nothing is created.
func TestGMGrantBagFullRejectsWhole(t *testing.T) {
	v := newEnv(t, true, 10)
	for i := range 8 {
		v.natural(t, int64(5000+i), i)
	}
	req := &pb.GrantTestItemsRequest{CharacterId: "11", RequestId: "g2",
		Stacks: []*pb.GrantStackSpec{{TemplateId: "mat_a", Amount: 1500}, {TemplateId: "pill", Amount: 1}}}
	want(t, v.grant(t, req), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if n := v.int(t, `SELECT count(*) FROM items WHERE source_class = 'TEST'`); n != 0 {
		t.Errorf("%d items created by a refused grant", n)
	}
}

// Requested slots, templates and quest items are checked before anything is
// created.
func TestGMGrantRefusals(t *testing.T) {
	v := newEnv(t, true, 10)
	v.natural(t, 5000, 3)
	for name, c := range map[string]struct {
		req  *pb.GrantTestItemsRequest
		code pb.ErrorCode
	}{
		"slot taken": {&pb.GrantTestItemsRequest{RequestId: "r1",
			Stacks: []*pb.GrantStackSpec{{TemplateId: "pill", Amount: 1, Slot: slotP(3)}}}, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID},
		"unknown stack": {&pb.GrantTestItemsRequest{RequestId: "r2",
			Stacks: []*pb.GrantStackSpec{{TemplateId: "nope", Amount: 1}}}, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN},
		"quest item": {&pb.GrantTestItemsRequest{RequestId: "r3",
			Stacks: []*pb.GrantStackSpec{{TemplateId: "q_scrap", Amount: 1}}}, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		"unknown quality": {&pb.GrantTestItemsRequest{RequestId: "r4",
			Equipment: []*pb.GrantEquipmentSpec{{TemplateId: "eq-lq-ring", QualityId: "gold"}}}, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN},
		"empty": {&pb.GrantTestItemsRequest{RequestId: "r5"}, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		// Natural-drop-only qualities (xian, shen) are never granted, test
		// assets included (总指挥 2026-12-08).
		"drop-only quality": {&pb.GrantTestItemsRequest{RequestId: "r6",
			Equipment: []*pb.GrantEquipmentSpec{{TemplateId: "eq-lq-ring", QualityId: "xian"}}}, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		"drop-only among others": {&pb.GrantTestItemsRequest{RequestId: "r7",
			Stacks:    []*pb.GrantStackSpec{{TemplateId: "pill", Amount: 1}},
			Equipment: []*pb.GrantEquipmentSpec{{TemplateId: "eq-lq-ring", QualityId: "ling"}, {TemplateId: "eq-lq-wpn-qm", QualityId: "shen"}}},
			pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
	} {
		c.req.CharacterId = "11"
		rep := v.grant(t, c.req)
		if rep.Result.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS || rep.Result.GetErrorCode() != c.code {
			t.Errorf("%s: %s %s, want %s", name, rep.Result.GetResult(), rep.Result.GetErrorCode(), c.code)
		}
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE source_class = 'TEST'`); n != 0 {
		t.Errorf("%d items created by refused grants", n)
	}
}
