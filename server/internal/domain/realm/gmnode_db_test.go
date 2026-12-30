package realm_test

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/loadout"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
)

// P2-S06b (总指挥 2026-12-25): GM sets the realm node of a test account's
// character through the server-only asset command
// ASSET_OPERATION_GM_SET_REALM_NODE: idempotent by request_id, refused for
// formal accounts and nodes outside the configured range, one audit row
// in the command's transaction, and nothing else moves (no breakthrough
// capacity, no arrival, no cultivation entry, no wallet, bag or ledger).

const gmOperator = "tester-1"

type gmEnv struct {
	*env
	svc       *realm.GMNodeService
	refreshed []int64
}

// newGMEnv is the growth env with the GM node command registered, the
// account's is_test set to test.
func newGMEnv(t *testing.T, test bool) *gmEnv {
	t.Helper()
	v := newEnv(t, rulesFor(t, "dev"))
	v.exec(t, `UPDATE accounts SET is_test = $2 WHERE account_id = $1`, acct, test)
	treg := tx.NewRegistry()
	if err := realm.Register(treg, realm.Deps{Rules: v.rules, Capacities: capacities(t), Tests: accounts(v)}); err != nil {
		t.Fatal(err)
	}
	if err := realm.RegisterGMNode(treg, gmNodeDeps(t, v)); err != nil {
		t.Fatal(err)
	}
	var err error
	v.e, err = tx.NewExecutor(tx.Deps{Store: requestdb.New(v.f.Pool), Registry: treg, Clock: v.clk, IDs: v.ids,
		ConfigHash: func() string { return cfg }, Log: slog.New(slog.DiscardHandler), Events: v.events,
		Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	g := &gmEnv{env: v}
	g.svc, err = realm.NewGMNodeService(realm.GMNodeServiceDeps{Exec: v.e, Accounts: itemdb.New(v.f.Pool),
		Audit: v.f.Pool, Clock: v.clk, Refresh: func(_ context.Context, c int64) (bool, error) {
			g.refreshed = append(g.refreshed, c)
			return true, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// gmNodeDeps are the GM node handler's collaborators as the game server
// wires them: the inventory capacities, the skill table and the class
// manuals (ISS-408).
func gmNodeDeps(t *testing.T, v *env) realm.GMNodeDeps {
	t.Helper()
	b := bind.Bind(formal(t))
	if !b.Skill.OK() || !b.Realm.OK() {
		t.Fatal(b.Skill.Err, b.Realm.Err)
	}
	lr, err := loadout.BindRules(formal(t), b.Skill.Params, b.Realm.Params)
	if err != nil {
		t.Fatal(err)
	}
	return realm.GMNodeDeps{Rules: v.rules, Tests: accounts(v), Capacities: capacities(t), Skill: lr.Skill, Manuals: lr}
}

func (g *gmEnv) set(c int64, req string, node uint32) (*pb.SetTestRealmNodeResponse, error) {
	return g.svc.Set(context.Background(), gmOperator, &pb.SetTestRealmNodeRequest{
		CharacterId: itoa(c), RequestId: req, Node: node})
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func wantGMCode(t *testing.T, what string, err error, code pb.ErrorCode) {
	t.Helper()
	var ge *realm.GMError
	if !errors.As(err, &ge) || ge.Code != code {
		t.Fatalf("%s: err %v, want %s", what, err, code)
	}
}

// assetFacts is everything an asset change would touch: wallets and their
// entries, items and their events, container capacities, cultivation
// entries, arrivals and the breakthrough bonus marks.
func (g *gmEnv) assetFacts(t *testing.T) [8]int64 {
	t.Helper()
	return [8]int64{
		g.int(t, `SELECT count(*) FROM wallet_entries`),
		g.int(t, `SELECT coalesce(sum(balance), 0) FROM wallets`),
		g.int(t, `SELECT count(*) FROM items`),
		g.int(t, `SELECT count(*) FROM item_events`),
		g.int(t, `SELECT coalesce(sum(capacity), 0) FROM containers`),
		g.int(t, `SELECT count(*) FROM cultivation_entries`),
		g.int(t, `SELECT coalesce(sum(jsonb_array_length(node_reached)), 0) FROM character_progress`),
		g.int(t, `SELECT coalesce(sum(cardinality(breakthrough_bonus_applied)), 0) FROM character_progress`),
	}
}

// A test character is set to node 5 (past the 炼气 boundary at 4) and back
// down to 2: lowering is allowed. Each set writes one audit row with the
// operator, the character, the account and the nodes from and to; the
// response carries them; the online character is told to reload.
func TestGMSetRealmNodeMovesATestCharacter(t *testing.T) {
	g := newGMEnv(t, true)
	before := g.assetFacts(t)
	resp, err := g.set(char, "gm-n1", 5)
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetResult().GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || resp.GetFromNode() != 1 ||
		resp.GetToNode() != 5 || !resp.GetProgressRefreshed() {
		t.Fatalf("response %v", resp)
	}
	if n, cu := g.progress(t, char); n != 5 || cu != 0 {
		t.Fatalf("node %d cultivation %d, want 5 and 0", n, cu)
	}
	g.clk.Advance(time.Minute)
	if resp, err = g.set(char, "gm-n2", 2); err != nil || resp.GetFromNode() != 5 || resp.GetToNode() != 2 {
		t.Fatalf("lowering: %v %v", resp, err)
	}
	if n, _ := g.progress(t, char); n != 2 {
		t.Fatalf("node %d after lowering, want 2", n)
	}
	var op, req string
	var from, to, account int64
	var at time.Time
	if err := g.f.Pool.QueryRow(context.Background(), `SELECT operator, request_id, account_id, node_from, node_to, set_at
		FROM gm_realm_node_sets WHERE character_id = $1 ORDER BY set_at LIMIT 1`, char).
		Scan(&op, &req, &account, &from, &to, &at); err != nil {
		t.Fatal(err)
	}
	if op != gmOperator || req != "gm-n1" || account != acct || from != 1 || to != 5 || !at.Equal(t0) {
		t.Fatalf("audit row %s %s %d %d→%d %v", op, req, account, from, to, at)
	}
	if n := g.int(t, `SELECT count(*) FROM gm_realm_node_sets WHERE character_id = $1`, char); n != 2 {
		t.Fatalf("%d audit rows, want 2", n)
	}
	if after := g.assetFacts(t); after != before {
		t.Fatalf("asset facts moved: %v → %v", before, after)
	}
	if len(g.refreshed) != 2 || g.refreshed[0] != char {
		t.Fatalf("refreshed %v", g.refreshed)
	}
}

// The same request_id returns the original result (same from and to,
// even after the node moved since); other content under it is
// REQUEST_ID_REUSED and changes nothing.
func TestGMSetRealmNodeIsIdempotent(t *testing.T) {
	g := newGMEnv(t, true)
	first, err := g.set(char, "gm-i1", 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.set(char, "gm-i2", 4); err != nil {
		t.Fatal(err)
	}
	again, err := g.set(char, "gm-i1", 3)
	if err != nil {
		t.Fatal(err)
	}
	if again.GetFromNode() != 1 || again.GetToNode() != 3 ||
		again.GetResult().GetCommittedAtUnixMs() != first.GetResult().GetCommittedAtUnixMs() {
		t.Fatalf("replay %v, first %v", again, first)
	}
	if n, _ := g.progress(t, char); n != 4 {
		t.Fatalf("replay moved the node to %d", n)
	}
	_, err = g.set(char, "gm-i1", 5)
	wantGMCode(t, "other node", err, pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED)
	if n, _ := g.progress(t, char); n != 4 {
		t.Fatalf("reused request moved the node to %d", n)
	}
	if n := g.int(t, `SELECT count(*) FROM gm_realm_node_sets`); n != 2 {
		t.Fatalf("%d audit rows, want 2", n)
	}
}

// A formal account's character is refused with GM_NOT_TEST_ACCOUNT and
// nothing changes: no progress, no audit row.
func TestGMSetRealmNodeRefusesFormalAccounts(t *testing.T) {
	g := newGMEnv(t, false)
	before := g.assetFacts(t)
	_, err := g.set(char, "gm-f1", 3)
	wantGMCode(t, "formal account", err, pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT)
	if n, cu := g.progress(t, char); n != 1 || cu != 0 {
		t.Fatalf("node %d cultivation %d after refusal", n, cu)
	}
	if n := g.int(t, `SELECT count(*) FROM gm_realm_node_sets`); n != 0 {
		t.Fatalf("%d audit rows after refusal", n)
	}
	if after := g.assetFacts(t); after != before {
		t.Fatalf("asset facts moved: %v → %v", before, after)
	}
	if len(g.refreshed) != 0 {
		t.Fatalf("refreshed %v after refusal", g.refreshed)
	}
}

// Nodes outside 1..the last configured node are GM_VALUE_OUT_OF_RANGE and
// change nothing; the last configured node itself is accepted. An unknown
// character is CHARACTER_NOT_FOUND.
func TestGMSetRealmNodeRange(t *testing.T) {
	g := newGMEnv(t, true)
	last := uint32(len(g.rules.Params.Nodes))
	for i, n := range []uint32{0, last + 1, 1000} {
		_, err := g.set(char, "gm-r"+itoa(int64(i+1)), n)
		wantGMCode(t, "node "+itoa(int64(n)), err, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE)
	}
	if n, _ := g.progress(t, char); n != 1 {
		t.Fatalf("node %d after out-of-range refusals", n)
	}
	if n := g.int(t, `SELECT count(*) FROM gm_realm_node_sets`); n != 0 {
		t.Fatalf("%d audit rows after refusals", n)
	}
	if _, err := g.set(char, "gm-last", last); err != nil {
		t.Fatalf("last node %d: %v", last, err)
	}
	_, err := g.set(999, "gm-x", 2)
	wantGMCode(t, "unknown character", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND)
}
