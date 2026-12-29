package starter_test

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/eligibility"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/domain/starter"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests of the starter weapon grant (ISS-305① 总指挥
// 2026-12-14) on a temporary schema with the formal configuration: the
// executor, the handler and the PostgreSQL stores as the game server wires
// them.

var t0 = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

const (
	acct   = int64(1)
	char   = int64(11)
	bag    = int64(101)
	charWh = int64(102)
	equip  = int64(103)
	acctWh = int64(104)
	reqID  = "starter:11:qr_e"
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

var (
	cfgOnce sync.Once
	cfgSnap *gamedata.Snapshot
	cfgErr  error
)

// formal loads the repository configuration once.
func formal(t *testing.T) bind.Bundle {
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
	return bind.Bind(cfgSnap)
}

type env struct {
	f *persisttest.Fixture
	e *tx.Executor
}

// newEnv builds a qmj character with a bag of bagCap slots, an equipment
// container, a character warehouse and an account warehouse; test is the
// account's is_test mark.
func newEnv(t *testing.T, test bool, bagCap int) *env { return newEnvWith(t, test, bagCap, false) }

// newEnvWith is newEnv with the reward stash wired as the grant's overflow
// (as the game server does) when stash is set.
func newEnvWith(t *testing.T, test bool, bagCap int, stash bool) *env {
	t.Helper()
	b := formal(t)
	if !b.Item.OK() {
		t.Fatal(b.Item.Err)
	}
	kits, err := bind.BindStarter(starterPointed{cfgSnap}, b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	f := persisttest.New(t)
	v := &env{f: f}
	v.exec(t, `INSERT INTO accounts (account_id, is_test, created_at, updated_at) VALUES ($1, $2, $3, $3)`, acct, test, t0)
	v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
		create_request_id, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', 'c11', '{}', 'c11', $3, $3)`, char, acct, t0)
	if _, err := assetinit.Insert(context.Background(), f.Pool, char, acct, []assetinit.Container{{ID: bag, Kind: "BAG", Capacity: bagCap},
		{ID: charWh, Kind: "CHAR_WAREHOUSE", Capacity: 10}, {ID: equip, Kind: "EQUIPPED", Capacity: 8},
		{ID: acctWh, Kind: "ACCOUNT_WAREHOUSE", Capacity: 10}}, nil, t0); err != nil {
		t.Fatal(err)
	}
	reg := tx.NewRegistry()
	d := starter.Deps{Kits: kits, Item: b.Item.Params}
	if stash {
		rules, err := reward.BindRules(cfgSnap, b.Econ.Params, b.Item.Params)
		if err != nil {
			t.Fatal(err)
		}
		if d.Stash, err = reward.NewRefundStash(func() reward.Rules { return rules }); err != nil {
			t.Fatal(err)
		}
	}
	if err := starter.Register(reg, d); err != nil {
		t.Fatal(err)
	}
	e, err := tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: reg, Clock: clock.NewFake(t0),
		IDs: id.NewSequence(70000), ConfigHash: func() string { return "cfg-1" }, Events: &events{},
		Log: slog.New(slog.DiscardHandler), Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	v.e = e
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

// grant runs the starter command of the character under requestID.
func (v *env) grant(t *testing.T, requestID string) tx.Reply {
	t.Helper()
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_STARTER_GRANT,
		requestID, &pb.StarterGrant{ClassId: "qmj", BundleId: "bundle_starter_qr_e"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd)
}

func (v *env) weapons(t *testing.T) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM items WHERE source_class = 'STARTER'`)
}

// held puts a weapon of template tpl at a location of the character (or,
// for the account warehouse, of its account).
func (v *env) held(t *testing.T, tpl, loc string) {
	t.Helper()
	var container, slot, equipSlot, ownerChar, ownerAcct any = nil, 0, nil, char, nil
	switch loc {
	case "BAG":
		container = bag
	case "CHAR_WAREHOUSE":
		container = charWh
	case "EQUIPPED":
		container, slot, equipSlot = equip, nil, "weapon"
	case "ACCOUNT_WAREHOUSE":
		container, ownerChar, ownerAcct = acctWh, nil, acct
	}
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, equip_slot, owner_character_id, owner_account_id, created_at, updated_at)
		VALUES (5000, 'EQUIPMENT', $1, 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', $2, $3, $2, $4, $5, $6, $7, $8, $8)`,
		tpl, loc, container, slot, equipSlot, ownerChar, ownerAcct, t0)
}

func want(t *testing.T, rep tx.Reply, r pb.AssetResult, code pb.ErrorCode) {
	t.Helper()
	if rep.Result.GetResult() != r || rep.Result.GetErrorCode() != code {
		t.Fatalf("result %s %s, want %s %s", rep.Result.GetResult(), rep.Result.GetErrorCode(), r, code)
	}
}

// The first grant puts the class's QR-E weapon (25 §3) in the bag: node 1,
// 灵品, aptitude 1.00, +0, one T1 qualified affix, character-bound, tutorial
// entitlement (sells and salvages for 0), source STARTER under the fixed
// request ID, with its CREATED ledger row; it is not equipped (B07).
func TestStarterGrantFirstEntry(t *testing.T) {
	v := newEnv(t, false, 20)
	rep := v.grant(t, reqID)
	want(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = 'eq_lq_wpn_qm' AND location = 'BAG' AND slot = 0
		AND container_id = $1 AND binding = 'CHARACTER' AND bound_owner_id = $2 AND source_class = 'STARTER'
		AND NOT test_marked AND root_event_id = $3`, bag, char, reqID); n != 1 {
		t.Fatalf("%d starter weapons in the bag", n)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE location = 'EQUIPPED'`); n != 0 {
		t.Error("the starter weapon was equipped")
	}
	if n := v.int(t, `SELECT count(*) FROM equipment_instances WHERE node = 1 AND item_level = 1 AND quality_id = 'ling'
		AND aptitude_micro = 1000000 AND enhance_level = 0 AND set_id IS NULL AND unique_id IS NULL
		AND progression_entitlement AND vendor_liability = 0 AND jsonb_array_length(affixes) = 1
		AND (affixes -> 0 ->> 'tier')::int = 1`); n != 1 {
		t.Error("equipment generation input is not the QR-E spec")
	}
	// 总指挥 2026-12-14：词条随机的种子由 character_id 派生，同一角色重试结果一样。
	if n := v.int(t, `SELECT count(*) FROM equipment_instances WHERE seed_branch = $1`,
		fmt.Sprintf("RNG_GEN/%d", starter.GenEvent(char))); n != 1 {
		t.Error("the generation seed is not derived from the character")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE event_type = 'CREATED' AND business_type = 'STARTER_GRANT'
		AND business_id = $1 AND request_id = $1`, reqID); n != 1 {
		t.Errorf("%d STARTER_GRANT ledger rows", n)
	}
	if p, err := econ.SaleProceeds(0, true); err != nil || p != 0 {
		t.Errorf("tutorial gear sells for %d (%v)", p, err)
	}
	g := rep.Result.GetGrants()
	if len(g) != 1 || g[0].GetRefId() != "eq_lq_wpn_qm" || g[0].GetNameKey() != "loc.item.eq_lq_wpn_qm.name" || !g[0].GetBound() {
		t.Errorf("grants %v", g)
	}
	if g[0].GetIconAssetId() != "EQP_EQLQWPNQM_DEFAULT_ICON_V001" {
		t.Errorf("starter weapon grant icon %q, want the template's icon_asset_id", g[0].GetIconAssetId())
	}
	if len(rep.Result.GetViews().GetContainers()) == 0 {
		t.Error("no bag view")
	}
}

// a) The request ID is fixed per character: entering again and concurrent
// logins grant once; repeats replay the stored result.
func TestStarterGrantOncePerCharacter(t *testing.T) {
	v := newEnv(t, false, 20)
	var wg sync.WaitGroup
	replies := make([]tx.Reply, 8)
	for i := range replies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			replies[i] = v.grant(t, starter.RequestID(char))
		}()
	}
	wg.Wait()
	for _, r := range replies {
		want(t, r, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	}
	if again := v.grant(t, reqID); !again.Replayed {
		t.Error("re-entry did not replay")
	}
	if n := v.weapons(t); n != 1 {
		t.Errorf("%d starter weapons, want 1", n)
	}
}

// b) "Already granted" is read from the ledger, not from possession: after
// the weapon is gone (sold, salvaged) and the stored result has expired,
// or under another request ID, nothing is granted again.
func TestStarterGrantLedgerDecides(t *testing.T) {
	v := newEnv(t, false, 20)
	want(t, v.grant(t, reqID), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	v.exec(t, `UPDATE items SET location = 'DESTROYED', container_id = NULL, container_kind = NULL, slot = NULL,
		owner_character_id = NULL WHERE source_class = 'STARTER'`)
	v.exec(t, `DELETE FROM asset_requests WHERE request_id = $1`, reqID)
	for _, req := range []string{reqID, "starter:other"} {
		rep := v.grant(t, req)
		want(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
		if len(rep.Result.GetGrants()) != 0 {
			t.Errorf("%s: granted %v again", req, rep.Result.GetGrants())
		}
	}
	if n := v.weapons(t); n != 1 {
		t.Errorf("%d starter weapons, want 1", n)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE business_type = 'STARTER_GRANT'`); n != 1 {
		t.Errorf("%d STARTER_GRANT ledger rows", n)
	}
}

// b) A class weapon of any realm held in the bag, equipped, in the character
// warehouse or in the account warehouse means no grant; another class's
// weapon does not count.
func TestStarterGrantSkipsHeldClassWeapon(t *testing.T) {
	for _, loc := range []string{"BAG", "EQUIPPED", "CHAR_WAREHOUSE", "ACCOUNT_WAREHOUSE"} {
		t.Run(loc, func(t *testing.T) {
			v := newEnv(t, false, 20)
			v.held(t, "eq_zj_wpn_qm", loc)
			rep := v.grant(t, reqID)
			want(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
			if n := v.weapons(t); n != 0 || len(rep.Result.GetGrants()) != 0 {
				t.Errorf("granted with a class weapon in %s", loc)
			}
		})
	}
	v := newEnv(t, false, 20)
	v.held(t, "eq_lq_wpn_zy", "BAG")
	want(t, v.grant(t, reqID), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := v.weapons(t); n != 1 {
		t.Error("another class's weapon blocked the grant")
	}
}

// A full bag refuses the grant: nothing is created.
func TestStarterGrantBagFull(t *testing.T) {
	v := newEnv(t, false, 1)
	v.held(t, "eq_lq_wpn_zy", "BAG")
	want(t, v.grant(t, reqID), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if n := v.weapons(t); n != 0 {
		t.Errorf("%d weapons created by a refused grant", n)
	}
}

// 总指挥 2026-12-30: a one-off grant is never lost to one refusal. With the
// stash wired, a full bag sends the weapon to pending claims in the same
// transaction: SUCCESS, the same binding, source STARTER, CREATED ledger
// row, the bag and PENDING_CLAIMS views and one grant line; a resend
// replays and grants nothing more.
func TestStarterGrantBagFullGoesToPendingClaims(t *testing.T) {
	v := newEnvWith(t, false, 1, true)
	v.held(t, "eq_lq_wpn_zy", "BAG")
	rep := v.grant(t, reqID)
	want(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	item := v.int(t, `SELECT item_id FROM items WHERE template_id = 'eq_lq_wpn_qm' AND location = 'PENDING_CLAIM'
		AND binding = 'CHARACTER' AND bound_owner_id = $1 AND source_class = 'STARTER' AND NOT test_marked
		AND root_event_id = $2 AND owner_character_id = $1`, char, reqID)
	if n := v.int(t, `SELECT count(*) FROM equipment_instances WHERE item_id = $1 AND node = 1 AND quality_id = 'ling'
		AND jsonb_array_length(affixes) = 1 AND seed_branch = $2`, item,
		fmt.Sprintf("RNG_GEN/%d", starter.GenEvent(char))); n != 1 {
		t.Error("stashed weapon lacks the QR-E equipment input")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = $1 AND event_type = 'CREATED'
		AND business_type = 'STARTER_GRANT' AND business_id = $2 AND request_id = $2`, item, reqID); n != 1 {
		t.Errorf("%d STARTER_GRANT ledger rows", n)
	}
	vw := rep.Result.GetViews()
	if !slices.Contains(vw.GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS) {
		t.Errorf("views kinds %v lack PENDING_CLAIMS", vw.GetKindsIncluded())
	}
	if es := vw.GetPendingClaims().GetEntries(); len(es) != 1 || !slices.Contains(es[0].GetItemIds(), fmt.Sprint(item)) {
		t.Errorf("stash entries %v, want one holding %d", es, item)
	}
	g := rep.Result.GetGrants()
	if len(g) != 1 || g[0].GetRefId() != "eq_lq_wpn_qm" || !g[0].GetBound() || g[0].GetNameKey() == "" {
		t.Errorf("grants %v", g)
	}
	if again := v.grant(t, reqID); !again.Replayed {
		t.Error("a resend did not replay")
	}
	v.exec(t, `DELETE FROM asset_requests WHERE request_id = $1`, reqID)
	if len(v.grant(t, reqID).Result.GetGrants()) != 0 || v.weapons(t) != 1 {
		t.Error("the ledger did not stop a second grant")
	}
	if n := v.int(t, `SELECT count(*) FROM pending_claims WHERE character_id = $1`, char); n != 1 {
		t.Errorf("stash entries %d, want 1", n)
	}
}

// With room the grant is unchanged even with the stash wired: bag slot, no
// stash entry, no PENDING_CLAIMS view.
func TestStarterGrantWithRoomUnchangedWithStash(t *testing.T) {
	v := newEnvWith(t, false, 20, true)
	rep := v.grant(t, reqID)
	want(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := v.int(t, `SELECT count(*) FROM items WHERE source_class = 'STARTER' AND location = 'BAG'`); n != 1 {
		t.Errorf("%d starter weapons in the bag", n)
	}
	if n := v.int(t, `SELECT count(*) FROM pending_claims`); n != 0 {
		t.Errorf("%d stash entries", n)
	}
	if slices.Contains(rep.Result.GetViews().GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS) {
		t.Error("PENDING_CLAIMS view without a stash entry")
	}
}

// A test account's stashed weapon is marked exactly as its bag grant is
// (same source class STARTER; the owner's test mark keeps it out of
// transfers through eligibility, TestStarterGrantTestAccount).
func TestStarterGrantStashedTestMark(t *testing.T) {
	mark := func(v *env) bool {
		var m bool
		if err := v.f.Pool.QueryRow(context.Background(), `SELECT test_marked FROM items WHERE source_class = 'STARTER'`).Scan(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	room := newEnvWith(t, true, 20, true)
	want(t, room.grant(t, reqID), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	full := newEnvWith(t, true, 1, true)
	full.held(t, "eq_lq_wpn_zy", "BAG")
	want(t, full.grant(t, reqID), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := full.int(t, `SELECT count(*) FROM items WHERE source_class = 'STARTER' AND location = 'PENDING_CLAIM'`); n != 1 {
		t.Fatalf("%d stashed starter weapons", n)
	}
	if mark(full) != mark(room) {
		t.Error("the stashed weapon's test mark differs from the bag grant's")
	}
}

// c) A test account's character gets the same STARTER weapon; the account's
// test mark keeps it out of every transfer as usual.
func TestStarterGrantTestAccount(t *testing.T) {
	v := newEnv(t, true, 20)
	want(t, v.grant(t, reqID), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := v.weapons(t); n != 1 {
		t.Fatalf("%d starter weapons", n)
	}
	in := eligibility.Instance{OwnerIsTest: true, Source: pb.SourceClass_SOURCE_CLASS_STARTER}
	if r := eligibility.Transfer(eligibility.EntryMarketList, in); r != eligibility.ReasonTestAccount {
		t.Errorf("test account starter weapon transfer: %v", r)
	}
}

// starterPointed points every class back at the interim starter bundle
// (ISS-305①): the formal data withdrew it once the forced tutorial went
// live (1398d64a, 2026-12-25), and the grant these tests cover still needs
// a kit to grant (same wrapper as inventory/displaystats_test.go).
type starterPointed struct{ bind.Source }

func (s starterPointed) ActiveRows(table string) []map[string]any {
	rows := s.Source.ActiveRows(table)
	if table != "class/classes" {
		return rows
	}
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		c := make(map[string]any, len(r))
		for k, v := range r {
			c[k] = v
		}
		c["starting_bundle_id"] = "bundle_starter_qr_e"
		out[i] = c
	}
	return out
}
