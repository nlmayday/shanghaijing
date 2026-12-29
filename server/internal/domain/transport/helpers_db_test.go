package transport_test

import (
	"context"
	"io"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/transport"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/relocdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Integration tests of the TELEPORT command on a temporary schema (persist
// README §3): the executor, the handler and the PostgreSQL stores as the
// game server wires them. The route fixture has the city hub, 青丘 (w01,
// lianqi) and 昆仑 (w05, huashen): NS-05 needs the 昆仑 route.

var t0 = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

const (
	acct     = int64(1)
	char     = int64(11)
	walletID = int64(201)
	stone    = "spirit_stone"
)

type env struct {
	f      *persisttest.Fixture
	e      *tx.Executor
	ledger *wallet.Ledger
	ws     *persist.WorldStateStore
	routes bind.Transport
	clk    *clock.Fake
	failAt bool
	snaps  int64
	funds  int // fund calls so far: each is its own ledger business
	events *recorder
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

func newEnv(t *testing.T, balance int64) *env {
	t.Helper()
	f := persisttest.New(t)
	ctx := context.Background()
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, clk: clock.NewFake(t0), routes: fixtureRoutes(t), events: &recorder{reg: reg}}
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
	if _, err := assetinit.Insert(ctx, f.Pool, char, acct, nil, []assetinit.Wallet{{ID: walletID, Currency: stone}}, t0); err != nil {
		t.Fatal(err)
	}
	cur, err := wallet.CurrenciesFromRows([]map[string]any{{"id": stone, "scope": "CHARACTER",
		"display_name_key": "loc.eco.currency.spirit_stone", "currency_id": "SPIRIT_STONE"}})
	if err != nil {
		t.Fatal(err)
	}
	ids := id.NewSequence(70000)
	if v.ledger, err = wallet.NewLedger(wallet.Deps{Store: walletdb.New(f.Pool), Clock: v.clk, IDs: ids, Currencies: cur,
		TestAccounts: db}); err != nil {
		t.Fatal(err)
	}
	v.fund(t, balance)
	v.ws = persist.NewWorldStateStore(f.Pool, v.clk)
	v.place(t, "city")
	v.e = v.executor(t, ids, db)
	return v
}

func (v *env) executor(t *testing.T, ids *id.Sequence, db *accountdb.Store) *tx.Executor {
	t.Helper()
	reg := tx.NewRegistry()
	if err := transport.Register(reg, transport.Deps{Routes: v.routes, Landings: landings{}, Ledger: v.ledger,
		Tests: db, Mover: relocdb.Mover{}}); err != nil {
		t.Fatal(err)
	}
	e, err := tx.NewExecutor(tx.Deps{Store: requestdb.New(v.f.Pool), Registry: reg, Clock: v.clk, IDs: ids,
		ConfigHash: func() string { return "cfg-1" }, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Events: v.events,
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
	id := "fund" + strconv.Itoa(v.funds)
	_, err := v.ledger.Post(context.Background(), wallet.Posting{WalletID: walletID, Direction: wallet.Credit, Amount: amount,
		BusinessType: "TEST_FUND", BusinessID: id, Leg: "char:11:fund", Source: wallet.SourceNatural,
		RequestID: id, RootEventID: id})
	if err != nil {
		t.Fatal(err)
	}
}

// place saves a world state row on a map (the world's last snapshot).
func (v *env) place(t *testing.T, m port.MapID) {
	t.Helper()
	v.snaps++ // each save is a newer snapshot
	st := port.CharacterState{Character: port.CharacterID(char), Map: m, PosXMM: 100, PosYMM: 200, HP: 900, MP: 300,
		SnapshotUnixMs: t0.UnixMilli() + v.snaps}
	if ok, err := v.ws.Save(context.Background(), st); err != nil || !ok {
		t.Fatalf("save state %v %v", ok, err)
	}
}

func (v *env) activate(t *testing.T, landmark string, m port.MapID) {
	t.Helper()
	a := port.WaystoneActivation{Character: port.CharacterID(char), RequestID: "waystone:11:" + landmark, LandmarkID: landmark, Map: m}
	if _, err := landmarkdb.New(v.f.Pool, v.clk).ActivateWaystone(context.Background(), a); err != nil {
		t.Fatal(err)
	}
}

func (v *env) run(t *testing.T, c *pb.AssetCommand, reserved map[string]int64) *pb.AssetCommandResult {
	t.Helper()
	cmd, err := tx.FromProto(tx.ScopeCharacter, char, acct, c, t0, 1)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Reserved = reserved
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

func (v *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := v.f.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return n
}

func (v *env) state(t *testing.T) port.CharacterState {
	t.Helper()
	st, _, err := v.ws.Load(context.Background(), port.CharacterID(char))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func teleport(req, route string, price int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT,
		Body: &pb.AssetCommand_Teleport{Teleport: &pb.Teleport{DestinationId: route, ExpectedPrice: price, CurrencyId: stone,
			NpcEntityId: 7}}}
}

// landings: the destination maps' spawn points.
type landings struct{}

func (landings) Landing(m, spawn string) (int32, int32, bool) {
	switch m + "/" + spawn {
	case "w01/sp_w01":
		return 1000, 2000, true
	case "w05/sp_w05":
		return 7000, 8000, true
	case "city/sp_city":
		return 3000, 4000, true
	}
	return 0, 0, false
}

// fixtureRoutes binds the test route table: city → 青丘, city → 昆仑 (both
// need their camp waystone), 青丘 → city and 昆仑 → city (FIXED_ONE, no
// discovery), base cost 50.
func fixtureRoutes(t *testing.T) bind.Transport {
	t.Helper()
	src := &source{tables: map[string][]map[string]any{
		bind.TransportTable: {
			route("to_kunlun", "city", "w05", "lm_kunlun", "DESTINATION_REGION", "field"),
			route("to_qingqiu", "city", "w01", "lm_qingqiu", "DESTINATION_REGION", "field"),
			route("qq_city", "w01", "city", "", "FIXED_ONE", "safe"),
			route("kl_city", "w05", "city", "", "FIXED_ONE", "safe"),
			closed(route("shut_qingqiu", "city", "w01", "", "DESTINATION_REGION", "field")),
		},
		"world/maps":         {{"map_id": "w01", "region_id": "qingqiu"}, {"map_id": "w05", "region_id": "kunlun"}},
		"world/regions":      {{"id": "qingqiu", "region_realm": "lianqi"}, {"id": "kunlun", "region_realm": "huashen"}},
		"realm/realms":       {{"id": "lianqi", "r_ratio_fp": int64(1000000)}, {"id": "huashen", "r_ratio_fp": int64(4000000)}},
		bind.RiskLevelsTable: {{"id": "safe"}, {"id": "field"}},
		bind.ServicesTable: {
			service("svc_city_tp", "to_kunlun", "to_qingqiu"), service("svc_city_kunlun", "to_kunlun"),
			service("svc_kl_tp", "kl_city"), {"service_id": "svc_shop", "type": "SHOP"},
			service("svc_city_shut", "shut_qingqiu", "to_qingqiu"),
		},
	}}
	tr, err := bind.BindTransport(src)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func route(id, origin, dest, landmark, rSource, risk string) map[string]any {
	r := map[string]any{"id": id, "display_name_key": "loc.npc.route." + id, "origin": origin, "destination": dest,
		"discovery_required": landmark != "", "cost": "param:NPC-TRANSPORT-V1/base_cost", "r_source": rSource,
		"currency_id": stone, "risk_id": risk, "spawn_id": "sp_" + dest}
	if landmark != "" {
		r["requires_landmark_id"] = landmark
	}
	return r
}

// closed marks a route row not open (npc/transport.open: false).
func closed(r map[string]any) map[string]any {
	r["open"] = false
	return r
}

// service is a TRANSPORT row of npc/shops offering the given routes.
func service(id string, routes ...string) map[string]any {
	ids := make([]any, len(routes))
	for i, r := range routes {
		ids[i] = r
	}
	return map[string]any{"service_id": id, "type": "TRANSPORT", "route_ids": ids}
}

type source struct{ tables map[string][]map[string]any }

func (s *source) Hash() string { return strings.Repeat("b", 64) }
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
	if id != "NPC-TRANSPORT-V1" {
		return gamedata.ParamSet{}, false
	}
	return gamedata.ParamSet{ID: id, Status: "active",
		Params: map[string]gamedata.Param{"base_cost": {Type: "_amount", Value: int64(50)}}}, true
}
