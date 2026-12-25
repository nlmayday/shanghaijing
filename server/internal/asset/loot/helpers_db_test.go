package loot_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests of the kill settlement, pickup and expiry on a
// temporary schema (persist README §3), wired as the game server wires
// them: the asset executor for pickups, the wallet ledger, the stores.

var t0 = time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)

const (
	acctA   = int64(1)
	acctB   = int64(2)
	charA   = int64(11)
	charB   = int64(12)
	bagA    = int64(101)
	questA  = int64(102)
	bagB    = int64(111)
	walletA = int64(201)
	walletB = int64(202)
	bagCap  = 4
	cfg     = "cfg-1"
	stone   = "spirit_stone"
	protect = 10 * time.Second
	ttl     = 60 * time.Second
)

var errInjected = errors.New("injected commit failure")

type env struct {
	f       *persisttest.Fixture
	svc     *loot.Service
	exec    *tx.Executor
	clk     *clock.Fake // the loot service's clock (settlement, expiry)
	execClk *clock.Fake // the executor's clock (pickup commit time)
	failTx  bool        // settlement and expiry commits fail while true
	failCmd bool        // executor commits fail while true
	events  *recorder
	hook    *recordHook
	// pickHook is the pickup hook every env registers.
	pickHook *pickHook
}

// recorder keeps emitted events and checks each against the registry.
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

func (r *recorder) refusals() []error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]error(nil), r.refused...)
}

func field(ev telemetry.Event, key string) (telemetry.Field, bool) {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return telemetry.Field{}, false
}

// recordHook is the kill hook (P2-B13 stand-in): it counts calls and can fail.
type recordHook struct {
	mu    sync.Mutex
	calls []loot.Settled
	fail  error
}

// hookEvent is the event the hook hands back for each eligible character
// (a registered one, as the quest domain's).
const hookEvent = "quest.objective.progressed"

func (h *recordHook) OnKill(_ context.Context, _ tx.Querier, s loot.Settled) ([]telemetry.Event, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.fail != nil {
		return nil, h.fail
	}
	h.calls = append(h.calls, s)
	var out []telemetry.Event
	for _, c := range s.Eligible {
		out = append(out, telemetry.Event{Name: hookEvent, Class: telemetry.ClassBusiness,
			OccurredUnixMs: s.At.UnixMilli(), Character: c, Account: acctA, RootEventID: s.DeathEvent,
			Fields: []telemetry.Field{telemetry.Int("quest_instance_id", 1), telemetry.String("quest_id", "q"),
				telemetry.String("objective_id", "o"), telemetry.String("event_kind", "KILL"),
				telemetry.Int("delta", 1), telemetry.Int("before", 0), telemetry.Int("after", 1)}})
	}
	return out, nil
}

// pickHook is the pickup hook (P2-B13 collect objectives stand-in).
type pickHook struct {
	mu    sync.Mutex
	calls []loot.Picked
	fail  error
}

func (h *pickHook) Emits() []string { return []string{hookEvent} }

func (h *pickHook) OnPickup(_ context.Context, _ tx.Querier, p loot.Picked) ([]telemetry.Event, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.fail != nil {
		return nil, h.fail
	}
	h.calls = append(h.calls, p)
	return []telemetry.Event{{Name: hookEvent, Class: telemetry.ClassBusiness, OccurredUnixMs: p.At.UnixMilli(),
		Character: p.Character, Account: acctA, RootEventID: p.RootEventID, RequestID: p.RequestID,
		Fields: []telemetry.Field{telemetry.Int("quest_instance_id", 1), telemetry.String("quest_id", "q"),
			telemetry.String("objective_id", "o"), telemetry.String("event_kind", "COLLECT"),
			telemetry.Int("delta", p.Amount), telemetry.Int("before", 0), telemetry.Int("after", p.Amount)}}}, nil
}

func (h *pickHook) seen() []loot.Picked {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.calls)
}

// testStacks are the stack templates of the tests.
type testStacks struct{}

func (testStacks) StackLimit(template string) (int64, bool) {
	switch template {
	case "mat_a", "quest_x":
		return 999, true
	}
	return 0, false
}

func (testStacks) Category(template string) (string, bool) {
	switch template {
	case "mat_a":
		return "MATERIAL", true
	case "quest_x":
		return "QUEST_ITEM", true
	}
	return "", false
}

// Icon is the configured icon_asset_id of the tests' templates (iconSword
// and iconMatA); other templates have none.
func (testStacks) Icon(template string) string {
	switch template {
	case "eq_sword":
		return iconSword
	case "mat_a":
		return iconMatA
	}
	return ""
}

// NameKey is the display_name_key of the tests' templates (nameSword and
// nameMatA); other templates have none.
func (testStacks) NameKey(template string) string {
	switch template {
	case "eq_sword":
		return nameSword
	case "mat_a":
		return nameMatA
	}
	return ""
}

const (
	iconSword = "ICON_SWORD"
	iconMatA  = "ICON_MAT_A"
	nameSword = "loc.item.eq_sword.name"
	nameMatA  = "loc.item.mat_a.name"
)

// testLoot: grades fan < ling < xian; the field pool never gives xian.
func testLoot() rloot.Params {
	return rloot.Params{Grades: []build.Grade{"fan", "ling", "xian"},
		QualityPools: []rloot.QualityPool{{ID: "p_field", Weights: []uint64{70, 30, 0}}},
		PoolSelect:   []rloot.PoolRule{{Pool: "p_field"}},
		Templates:    []rloot.TemplateDef{{ID: "eq_sword", Slot: "weapon"}, {ID: "eq_ring", Slot: "ring"}}}
}

func newEnv(t *testing.T, opts ...func(*loot.Deps)) *env {
	t.Helper()
	f := persisttest.New(t)
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, clk: clock.NewFake(t0), execClk: clock.NewFake(t0), events: &recorder{reg: reg}, hook: &recordHook{},
		pickHook: &pickHook{}}
	v.seed(t)
	ids := id.NewSequence(50_000)
	treg := tx.NewRegistry()
	if err := loot.Register(treg, testStacks{}, nil, v.pickHook); err != nil {
		t.Fatal(err)
	}
	v.exec, err = tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: treg, Clock: v.execClk, IDs: ids,
		ConfigHash: func() string { return cfg }, Events: v.events, Log: slog.New(slog.DiscardHandler),
		BeforeCommit: func(context.Context, tx.Command) error { return v.fault(v.failCmd) },
		Config:       tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	cur, err := wallet.CurrenciesFromRows([]map[string]any{{"id": stone, "scope": "CHARACTER"}})
	if err != nil {
		t.Fatal(err)
	}
	tests := accountdb.New(f.Pool)
	ledger, err := wallet.NewLedger(wallet.Deps{Store: walletdb.New(f.Pool), Clock: v.clk, IDs: ids, Currencies: cur,
		TestAccounts: tests, Events: v.events})
	if err != nil {
		t.Fatal(err)
	}
	d := loot.Deps{Pool: f.Pool, Exec: v.exec, Accounts: itemdb.New(f.Pool), Ledger: ledger, Tests: tests,
		Catalog: loot.ConfigCatalog{Loot: testLoot(), Stacks: testStacks{}, Currencies: cur}, Clock: v.clk, IDs: ids,
		Events: v.events, Log: slog.New(slog.DiscardHandler), KillHook: v.hook, CommitTimeout: 10 * time.Second,
		BeforeCommit: func(context.Context) error { return v.fault(v.failTx) }}
	for _, o := range opts {
		o(&d)
	}
	v.svc, err = loot.New(d)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (v *env) fault(on bool) error {
	if on {
		return errInjected
	}
	return nil
}

func (v *env) seed(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	for _, a := range []int64{acctA, acctB} {
		v.exec0(t, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, a, t0)
	}
	for i, c := range []int64{charA, charB} {
		v.exec0(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', $3, '{}', $3, $4, $4)`,
			c, []int64{acctA, acctB}[i], "c"+strconv.FormatInt(c, 10), t0)
	}
	if _, err := assetinit.Insert(ctx, v.f.Pool, charA, acctA, []assetinit.Container{{ID: bagA, Kind: "BAG", Capacity: bagCap},
		{ID: questA, Kind: "QUEST_BAG", Capacity: 2}}, []assetinit.Wallet{{ID: walletA, Currency: stone}}, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := assetinit.Insert(ctx, v.f.Pool, charB, acctB, []assetinit.Container{{ID: bagB, Kind: "BAG", Capacity: bagCap}},
		[]assetinit.Wallet{{ID: walletB, Currency: stone}}, t0); err != nil {
		t.Fatal(err)
	}
}

func (v *env) exec0(t *testing.T, sql string, args ...any) {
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

// fillBag puts a stack of another template in every free bag slot of A.
func (v *env) fillBag(t *testing.T, from int) {
	t.Helper()
	for s := from; s < bagCap; s++ {
		v.exec0(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
			container_id, container_kind, slot, owner_character_id, created_at, updated_at)
			VALUES ($1, 'STACK', 'filler', 1, 'UNBOUND', 'NATURAL', 'drop:1', 'BAG', $2, 'BAG', $3, $4, $5, $5)`,
			int64(9000+s), bagA, s, charA, t0)
	}
}

// counts is the number of rows a settlement writes, for "nothing written".
func (v *env) counts(t *testing.T) [7]int64 {
	t.Helper()
	var out [7]int64
	for i, q := range []string{`SELECT count(*) FROM kill_settlements`, `SELECT count(*) FROM ground_drops`,
		`SELECT count(*) FROM items WHERE location = 'GROUND'`, `SELECT count(*) FROM wallet_entries`,
		`SELECT count(*) FROM cultivation_entries`, `SELECT count(*) FROM kill_loot_audit`,
		`SELECT count(*) FROM item_events`} {
		out[i] = v.int(t, q)
	}
	return out
}

// Plan IDs derive from the death: drops death*10+1 (equipment) and +2
// (material), items +5 and +6.
func equipDrop(d uint64) int64 { return int64(d)*10 + 1 }
func matDrop(d uint64) int64   { return int64(d)*10 + 2 }
func equipItem(d uint64) int64 { return int64(d)*10 + 5 }
func matItem(d uint64) int64   { return int64(d)*10 + 6 }

// plan is a normal-monster death owned by owner (0: no owner): one
// equipment, one material stack of 3, 5 spirit stone and 10 cultivation
// for the owner, and the four draws' audit.
func plan(d uint64, owner int64) lootplan.Plan {
	death := lootplan.DeathEventID(d)
	o, protectedUntil := lootplan.Owner{Kind: lootplan.OwnerNone}, int64(0)
	if owner != 0 {
		o, protectedUntil = lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: owner}, t0.Add(protect).UnixMilli()
	}
	src := instance.Source{Class: "NATURAL", EventID: death.String(), MapID: "qingqiu", Region: "outer",
		MonsterTemplateID: "mon_fox"}
	equip := lootplan.Drop{DropID: equipDrop(d), DrawSeq: lootplan.SeqEquipment, Kind: lootplan.RollEquipment,
		Item: instance.Item{ID: equipItem(d), Kind: instance.KindEquipment, TemplateID: "eq_sword", Amount: 1,
			Binding: instance.Unbound, RootEventID: death.RootEvent(), Source: src,
			Place: instance.AtRef(instance.LocGround, equipDrop(d), 0)},
		Equipment: &instance.Equipment{ItemLevel: 3, Node: 1, SlotID: "weapon", QualityID: "ling", AptitudeBandID: "mid",
			AptitudeMicro: 1_000_000, BaseShare: 100, RuleVersion: "item-v1", SeedBranch: "gen:77"},
		PosXMM: 1000, PosYMM: 2000, Owner: o, ProtectedUntilUnixMs: protectedUntil,
		ExpiresAtUnixMs: t0.Add(ttl).UnixMilli(), VendorLiability: 12}
	mat := lootplan.Drop{DropID: matDrop(d), DrawSeq: lootplan.SeqMaterial, Kind: lootplan.RollMaterial,
		Item: instance.Item{ID: matItem(d), Kind: instance.KindStack, TemplateID: "mat_a", Amount: 3,
			Binding: instance.Unbound, RootEventID: death.RootEvent(), Source: src,
			Place: instance.AtRef(instance.LocGround, matDrop(d), 0)},
		PosXMM: 1000, PosYMM: 2000, Owner: o, ProtectedUntilUnixMs: protectedUntil, ExpiresAtUnixMs: t0.Add(ttl).UnixMilli()}
	p := lootplan.Plan{DeathEvent: death, KilledAtUnixMs: t0.UnixMilli(),
		Source: lootplan.Source{MapID: "qingqiu", MapInstance: "qingqiu#1", Region: "outer", MonsterTemplateID: "mon_fox",
			MonsterEntityID: 77, Tier: "NORMAL", LootProfileID: "normal", Node: 1, PosXMM: 1000, PosYMM: 2000},
		SeedVersion: lootplan.CurrentSeedVersion(), ConfigHash: cfg, FormulaVersion: "loot-v1", GenEventIDs: []uint64{77},
		Attribution: lootplan.Attribution{Rule: lootplan.RuleFirstHit, Owner: o},
		Drops:       []lootplan.Drop{equip, mat},
		Rolls: []lootplan.RollAudit{
			{DrawSeq: lootplan.SeqEquipment, Kind: lootplan.RollEquipment, Roll: rloot.Roll{PoolID: "p_field", RollValue: 7,
				ResultTemplate: "eq_sword", Quality: "ling"}, ResultItemID: equipItem(d), RecipientCharacterID: owner, DropID: equipDrop(d)},
			{DrawSeq: lootplan.SeqSoul, Kind: lootplan.RollSoul, Roll: rloot.Roll{PoolID: rloot.PoolSoul}},
			{DrawSeq: lootplan.SeqMaterial, Kind: lootplan.RollMaterial, Roll: rloot.Roll{PoolID: rloot.PoolMaterial},
				ResultItemID: matItem(d), RecipientCharacterID: owner, DropID: matDrop(d)},
			{DrawSeq: lootplan.SeqSpiritStone, Kind: lootplan.RollSpiritStone, Roll: rloot.Roll{PoolID: rloot.PoolStone},
				RecipientCharacterID: owner},
		}}
	if owner != 0 {
		p.Attribution.Participants = []lootplan.Participant{{CharacterID: owner, Qualified: true}}
		p.Attribution.Eligible = []int64{owner}
		p.Grants = []lootplan.Grant{{CharacterID: owner, CurrencyID: stone, SpiritStone: 5, Cultivation: 10}}
	}
	return withHash(p)
}

func withHash(p lootplan.Plan) lootplan.Plan {
	h, err := p.Hash()
	if err != nil {
		panic(err)
	}
	p.PlanHash = h
	return p
}

func (v *env) settle(t *testing.T, p lootplan.Plan) lootplan.SettleResult {
	t.Helper()
	res, err := v.svc.SettleKill(context.Background(), p)
	if err != nil {
		t.Fatalf("settle %d: %v", p.DeathEvent, err)
	}
	return res
}

func pickReq(char int64, req string, drop int64) lootplan.PickupRequest {
	return lootplan.PickupRequest{CharacterID: char, RequestID: req, DropID: drop, Tick: 1, ReceivedUnixMs: t0.UnixMilli()}
}
