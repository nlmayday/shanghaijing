package shop_test

import (
	"context"
	"io"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Integration tests of SHOP_BUY and SHOP_BUY_UNDO on a temporary schema
// (persist README §3): the executor, the handlers and the PostgreSQL stores
// as the game server wires them. The offer fixture has shops in 黑水 (筑基)
// and 昆仑 (化神) and a city pharmacy (NS-01 needs the 昆仑 material).

// t0 is 2026-12-14 10:00 in business time (Asia/Shanghai); the next
// business day starts at 2026-12-15 05:00 local, 2026-12-14 21:00 UTC.
var (
	t0       = time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC)
	nextDay  = time.Date(2026, 12, 14, 21, 0, 0, 0, time.UTC)
	cfgHash  = "cfg-1"
	bagSlots = 4
)

const (
	acct     = int64(1)
	char     = int64(11)
	walletID = int64(201)
	bag      = int64(301)
	stone    = "spirit_stone"

	success  = pb.AssetResult_ASSET_RESULT_SUCCESS
	rejected = pb.AssetResult_ASSET_RESULT_REJECTED
)

type env struct {
	f       *persisttest.Fixture
	e       *tx.Executor
	ledger  *wallet.Ledger
	clk     *clock.Fake
	ids     *id.Sequence
	catalog atomic.Pointer[bind.Shops]
	viewer  *shop.Viewer
	deps    shop.Deps
	failAt  bool
	funds   int
	events  *recorder
}

// recorder keeps the events the executor emits after commits, checked
// against the telemetry registry as the production sink does.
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

func field(ev telemetry.Event, key string) (telemetry.Field, bool) {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return telemetry.Field{}, false
}

func calendar(t *testing.T) clock.Calendar {
	t.Helper()
	cal, err := clock.LoadCalendar(clock.DefaultZone)
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func newEnv(t *testing.T, balance int64) *env {
	t.Helper()
	f := persisttest.New(t)
	ctx := context.Background()
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, clk: clock.NewFake(t0), ids: id.NewSequence(70000), events: &recorder{reg: reg}}
	v.setCatalog(t, fixtureSource())
	db := accountdb.New(f.Pool)
	a := account.Account{ID: acct, AuthState: account.AuthAuthenticated, CreatedAt: t0, UpdatedAt: t0}
	cred := account.Credential{ID: 1001, AccountID: acct, Method: account.MethodPwd, Identifier: "alice",
		SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: t0, UpdatedAt: t0}
	if err := db.CreateAccount(ctx, a, cred); err != nil {
		t.Fatal(err)
	}
	ch := account.Character{ID: char, AccountID: acct, ClassID: "qmj", DisplayName: "青云",
		Appearance: map[string]string{"preset_id": "p1"}, CreateRequestID: "r1", CreatedAt: t0, UpdatedAt: t0}
	if err := db.CreateCharacter(ctx, ch, "青云"); err != nil {
		t.Fatal(err)
	}
	cs := []assetinit.Container{{ID: bag, Kind: "BAG", Capacity: bagSlots}}
	if _, err := assetinit.Insert(ctx, f.Pool, char, acct, cs, []assetinit.Wallet{{ID: walletID, Currency: stone}}, t0); err != nil {
		t.Fatal(err)
	}
	cur, err := wallet.CurrenciesFromRows([]map[string]any{{"id": stone, "scope": "CHARACTER",
		"display_name_key": stoneNameKey, "currency_id": stoneCode}})
	if err != nil {
		t.Fatal(err)
	}
	if v.ledger, err = wallet.NewLedger(wallet.Deps{Store: walletdb.New(f.Pool), Clock: v.clk, IDs: v.ids, Currencies: cur,
		TestAccounts: db}); err != nil {
		t.Fatal(err)
	}
	v.fund(t, balance)
	bb, err := bind.BindBuyback(fixtureSource())
	if err != nil {
		t.Fatal(err)
	}
	deps := shop.Deps{Catalog: v.current, Ledger: v.ledger, Tests: db, Calendar: calendar(t),
		Buyback: func() bind.Buyback { return bb }}
	v.deps = deps
	v.e = v.executor(t, deps)
	if v.viewer, err = shop.NewViewer(deps, f.Pool, v.clk, func() string { return cfgHash }); err != nil {
		t.Fatal(err)
	}
	return v
}

func (v *env) current() shop.Catalog { return v.catalog.Load() }

func (v *env) setCatalog(t *testing.T, src *source) {
	t.Helper()
	s, err := bind.BindShops(src)
	if err != nil {
		t.Fatal(err)
	}
	v.catalog.Store(&s)
}

func (v *env) executor(t *testing.T, deps shop.Deps) *tx.Executor {
	t.Helper()
	reg := tx.NewRegistry()
	if err := shop.Register(reg, deps); err != nil {
		t.Fatal(err)
	}
	if err := inventory.Register(reg, inventory.Deps{Stacks: inventory.BindTemplates(fixtureSource()), UnlockCooldown: time.Second,
		SortKeys: []string{"kind", "template_id", "binding", "source_class", "expires_at", "amount_desc"}}); err != nil {
		t.Fatal(err)
	}
	e, err := tx.NewExecutor(tx.Deps{Store: requestdb.New(v.f.Pool), Registry: reg, Clock: v.clk, IDs: v.ids,
		ConfigHash: func() string { return cfgHash }, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Events: v.events,
		BeforeCommit: func(context.Context, tx.Command) error {
			if v.failAt {
				return context.DeadlineExceeded
			}
			return nil
		},
		Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// fund credits the wallet through the ledger (a natural income).
func (v *env) fund(t *testing.T, amount int64) {
	t.Helper()
	if amount == 0 {
		return
	}
	v.funds++
	ref := "fund" + strconv.Itoa(v.funds)
	_, err := v.ledger.Post(context.Background(), wallet.Posting{WalletID: walletID, Direction: wallet.Credit, Amount: amount,
		BusinessType: "TEST_FUND", BusinessID: ref, Leg: "char:11:fund", Source: wallet.SourceNatural,
		RequestID: ref, RootEventID: ref})
	if err != nil {
		t.Fatal(err)
	}
}

// put creates a stack directly in a bag slot (another source than the shop).
func (v *env) put(t *testing.T, item int64, template string, amount int64, slot int) {
	t.Helper()
	ctx := context.Background()
	txn, err := v.f.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txn.Rollback(ctx) }()
	op := &instance.Op{RequestID: "put" + strconv.FormatInt(item, 10), RootEventID: "drop:put", BusinessType: "TEST_PUT",
		BusinessID: strconv.FormatInt(item, 10), ConfigHash: cfgHash, Character: char, Account: acct, Now: t0, IDs: v.ids}
	it := instance.Item{ID: item, Kind: instance.KindStack, TemplateID: template, Amount: amount, Binding: instance.Unbound,
		Source: instance.Source{Class: "NATURAL"}, RootEventID: "drop:put",
		Place: instance.InSlot(instance.LocBag, bag, "BAG", slot, char)}
	if _, err := instance.Create(ctx, itemdb.New(txn), op, it, nil); err != nil {
		t.Fatal(err)
	}
	if err := txn.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func (v *env) activate(t *testing.T, landmark string, m port.MapID) {
	t.Helper()
	a := port.WaystoneActivation{Character: port.CharacterID(char), RequestID: "waystone:11:" + landmark, LandmarkID: landmark, Map: m}
	if _, err := landmarkdb.New(v.f.Pool, v.clk).ActivateWaystone(context.Background(), a); err != nil {
		t.Fatal(err)
	}
}

func (v *env) run(t *testing.T, c *pb.AssetCommand) *pb.AssetCommandResult {
	t.Helper()
	cmd, err := tx.FromProto(tx.ScopeCharacter, char, acct, c, v.clk.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	// The map loop's precheck resolves the named NPC's configured npc_id
	// (ISS-306⑤).
	cmd.NPC = testNPC
	return v.e.Execute(context.Background(), cmd).Result
}

func (v *env) balance(t *testing.T) int64 {
	t.Helper()
	w, err := v.ledger.Wallet(context.Background(), walletID)
	if err != nil {
		t.Fatal(err)
	}
	return w.Balance
}

func (v *env) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := v.f.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return n
}

// purchased is the character's counter of an offer in every period.
func (v *env) purchased(t *testing.T, offer string) int64 {
	t.Helper()
	return v.count(t, `SELECT coalesce(sum(purchased), 0) FROM shop_purchase_counters
		WHERE scope = 'CHARACTER' AND owner_id = $1 AND offer_id = $2`, char, offer)
}

// orderItems is the instances an order delivered.
func (v *env) orderItems(t *testing.T, req string) []int64 {
	t.Helper()
	var ids []int64
	if err := v.f.Pool.QueryRow(context.Background(), `SELECT item_ids FROM shop_orders WHERE character_id = $1
		AND request_id = $2`, char, req).Scan(&ids); err != nil {
		t.Fatalf("order %s: %v", req, err)
	}
	return ids
}

func (v *env) view(t *testing.T, shopID string) *pb.ShopView {
	t.Helper()
	sv, err := v.viewer.View(context.Background(), char, acct, shopID)
	if err != nil {
		t.Fatal(err)
	}
	return sv
}

func offerIn(sv *pb.ShopView, id string) *pb.ShopOffer {
	for _, o := range sv.GetOffers() {
		if o.GetOfferId() == id {
			return o
		}
	}
	return nil
}

func buy(req, shopID, offer string, version uint32, qty, price int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY,
		Body: &pb.AssetCommand_ShopBuy{ShopBuy: &pb.ShopBuy{ShopId: shopID, OfferId: offer, OfferVersion: version,
			Quantity: qty, ExpectedPrice: price, CurrencyId: stone, NpcEntityId: 7}}}
}

func undo(req, purchase string) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY_UNDO,
		Body: &pb.AssetCommand_ShopBuyUndo{ShopBuyUndo: &pb.ShopBuyUndo{PurchaseRequestId: purchase, NpcEntityId: 7}}}
}

func wantResult(t *testing.T, res *pb.AssetCommandResult, want pb.AssetResult, code pb.ErrorCode) {
	t.Helper()
	if res.GetResult() != want || res.GetErrorCode() != code {
		t.Fatalf("result %s %s, want %s %s", res.GetResult(), res.GetErrorCode(), want, code)
	}
}

// fixtureSource is the shop configuration of the tests: 黑水 (筑基) sells
// the tier-2 potion, 昆仑 (化神) the tier-2 potion, its bound material
// (NS-01) and an unbound stocked offer, the city pharmacy tiers 1 to 5.
func fixtureSource() *source {
	undoRef := "param:NPC-SHOP-V1/undo_window_ms"
	templates := []map[string]any{
		{"template_id": "mat_hs", "display_name_key": "loc.item.mat_hs.name", "category": "MATERIAL", "stack_limit_count": int64(999),
			"droppable": true, "icon_asset_id": iconMatHS},
	}
	offers := []map[string]any{
		offer("o_bs_hp2", "svc_bs_shop", "hp_t2", 10, 2, 2, int64(30), nil),
		offer("o_kl_hp2", "svc_kl_shop", "hp_t2", 10, 2, 5, int64(30), nil),
		offer("o_kl_ref", "svc_kl_shop", "mat_hs", 25, 0, 0, int64(5), nil),
		offer("o_kl_stock", "svc_kl_shop", "mat_hs", 25, 0, 0, nil, int64(3)),
	}
	for tier := int64(1); tier <= 5; tier++ {
		tpl := "hp_t" + strconv.FormatInt(tier, 10)
		templates = append(templates, map[string]any{"template_id": tpl, "display_name_key": "loc.item." + tpl + ".name",
			"category": "CONSUMABLE", "stack_limit_count": int64(99), "realm_tier": tier, "use_kind": "RECOVER_HP",
			"droppable": true, "icon_asset_id": iconPotion})
		offers = append(offers, offer("o_city_hp"+strconv.FormatInt(tier, 10), "svc_city_shop", tpl, 10, tier, 5, int64(30), nil))
	}
	offers[3]["binding"] = "UNBOUND"
	return &source{tables: map[string][]map[string]any{
		"world/maps": {{"map_id": "w01", "region_id": "qingqiu"}, {"map_id": "w02", "region_id": "heishui"},
			{"map_id": "w03", "region_id": "chiyan"}, {"map_id": "w05", "region_id": "kunlun"}, {"map_id": "city", "region_id": "hub"}},
		"world/regions": {{"id": "qingqiu", "region_realm": "lianqi"}, {"id": "heishui", "region_realm": "zhuji"},
			{"id": "chiyan", "region_realm": "jindan"}, {"id": "kunlun", "region_realm": "huashen"}, {"id": "hub", "hub": true}},
		"realm/realms": {
			{"id": "lianqi", "realm_order": int64(1), "r_ratio_fp": int64(1000000)},
			{"id": "zhuji", "realm_order": int64(2), "r_ratio_fp": int64(1414214)},
			{"id": "jindan", "realm_order": int64(3), "r_ratio_fp": int64(2000000)},
			{"id": "yuanying", "realm_order": int64(4), "r_ratio_fp": int64(2828427)},
			{"id": "huashen", "realm_order": int64(5), "r_ratio_fp": int64(4000000)},
		},
		"eco/currencies":      {{"id": stone, "currency_id": "SPIRIT_STONE", "scope": "CHARACTER"}},
		"item/item_templates": templates,
		"item/equipment_templates": {{"template_id": "eq_weapon_lq", "display_name_key": "loc.item.eq_weapon_lq.name",
			"icon_asset_id": iconWeapon}},
		bind.ServicesTable: {
			{"service_id": "svc_bs_shop", "type": "SHOP", "purchase_undo_window_ms_ref": undoRef, "tier_source": "REGION"},
			{"service_id": "svc_kl_shop", "type": "SHOP", "purchase_undo_window_ms_ref": undoRef, "tier_source": "REGION"},
			{"service_id": "svc_city_shop", "type": "SHOP", "purchase_undo_window_ms_ref": undoRef,
				"tier_source": "ACTIVATED_LANDMARKS"},
		},
		bind.NPCsTable: {
			{"npc_id": "npc_bs", "region": "heishui", "map_id": "w02", "service_ids": []any{"svc_bs_shop"}},
			{"npc_id": "npc_kl", "region": "kunlun", "map_id": "w05", "service_ids": []any{"svc_kl_shop"}},
			{"npc_id": "npc_city", "region": "hub", "map_id": "city", "service_ids": []any{"svc_city_shop"}},
		},
		bind.OffersTable: offers,
		// The buyback rules (P2-B11): a list of 2 entries, so a third sale
		// evicts; quality and band lists as the formal ones.
		bind.InventoryRulesTable: {{"id": "inventory_default", "buyback_list_cap_ref": invParams + "buyback.list_cap_count",
			"buyback_ttl_ref": invParams + "buyback.ttl_ms", "buyback_overflow_policy": "EVICT_OLDEST"}},
		"item/qualities": {{"quality_id": "fan"}, {"quality_id": "ling"}, {"quality_id": "bao"}, {"quality_id": "xian"},
			{"quality_id": "shen"}},
		"affix/aptitude_bands": {{"band_id": "normal"}, {"band_id": "excellent"}, {"band_id": "rare"},
			{"band_id": "superb"}, {"band_id": "natural_limit"}},
	}}
}

const invParams = "param:ACCOUNT-INVENTORY-RULES-V1/"

// The spirit stone row's display name key and business currency_id (the
// currency line of a result's costs and grants, P2-B11b).
const (
	stoneNameKey = "loc.eco.currency.spirit_stone"
	// Configured icon_asset_id of the fixture templates (they do not follow
	// the template ID: every potion tier shares one).
	iconMatHS  = "ICON_MAT_HS"
	iconPotion = "ICON_POTION"
	iconWeapon = "ICON_WEAPON_LQ"
	stoneCode  = "SPIRIT_STONE"
)

// testNPC is the configured npc_id the commands' NPC resolves to.
const testNPC = "npc_bs"

// fixtureBuybackCap is the fixture's buyback list size.
const fixtureBuybackCap = 2

// offer is one npc/offers row: tier > 0 is an ITEM_REALM_TIER potion, 0 a
// SHOP_REGION offer; limit and stock are nil or an int64.
func offer(id, shopID, item string, base, tier, maxTier int64, limit, stock any) map[string]any {
	o := map[string]any{"id": id, "offer_id": id, "offer_version": int64(1), "shop_id": shopID, "item_id": item,
		"currency": "SPIRIT_STONE", "base_price": base, "r_source": "SHOP_REGION", "binding": "CHARACTER_ON_PURCHASE",
		"stock": stock, "limit": limit, "reset": nil, "buyback_eligible": false}
	if tier > 0 {
		o["r_source"], o["realm_tier"], o["max_realm_tier"] = "ITEM_REALM_TIER", tier, maxTier
	}
	if limit != nil {
		o["limit_scope"], o["reset"] = "CHARACTER", "BUSINESS_DAY"
	}
	return o
}

type source struct{ tables map[string][]map[string]any }

func (s *source) Hash() string { return strings.Repeat("c", 64) }
func (s *source) Tables() []string {
	out := make([]string, 0, len(s.tables))
	for n := range s.tables {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
func (s *source) ActiveRows(t string) []map[string]any { return s.tables[t] }
func (s *source) ParamSet(id string) (gamedata.ParamSet, bool) {
	if id == "ACCOUNT-INVENTORY-RULES-V1" {
		return gamedata.ParamSet{ID: id, Status: "active", Params: map[string]gamedata.Param{
			"buyback.list_cap_count":                 {Type: "_count", Value: int64(fixtureBuybackCap)},
			"buyback.ttl_ms":                         {Type: "_ms", Value: int64(86400000)},
			"lock.unlock_cooldown_ms":                {Type: "_ms", Value: int64(1000)},
			"sell.batch_protected_quality_ids":       {Type: "_ids", Value: []any{"bao", "xian", "shen"}},
			"sell.batch_protected_aptitude_band_ids": {Type: "_ids", Value: []any{"superb", "natural_limit"}},
		}}, true
	}
	if id != "NPC-SHOP-V1" {
		return gamedata.ParamSet{}, false
	}
	return gamedata.ParamSet{ID: id, Status: "active",
		Params: map[string]gamedata.Param{"undo_window_ms": {Type: "_ms", Value: int64(300000)}}}, true
}
