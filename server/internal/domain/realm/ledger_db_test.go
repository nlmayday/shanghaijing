package realm_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// P2-B09c (总指挥 2026-12-15): a grant entry records what reached the
// character (amount) and what it offered before a boundary or the last
// node cut it (offered_amount); the breakthrough's spend entry emits
// progress.cultivation.changed with source BREAKTHROUGH. The ledger
// reconciles at every step: the sum of all entries = the requirements of
// the minor nodes passed + the cultivation inside the current node.

// openSource opens the temporary breakthrough at every boundary, so a
// test can walk the formal nodes up to the last one.
type openSource struct {
	bind.Source
	from []any
}

func (s openSource) ActiveRows(table string) []map[string]any {
	if table != realm.TempBreakthroughTable {
		return s.Source.ActiveRows(table)
	}
	return []map[string]any{{"enabled": true, "environment_scope": []any{"dev"}, "from_node_ids": s.from}}
}

// allOpen binds the formal rules with every boundary open in dev.
func allOpen(t *testing.T) realm.Rules {
	t.Helper()
	s := formal(t)
	b := bind.Bind(s)
	if !b.Realm.OK() {
		t.Fatal(b.Realm.Err)
	}
	var from []any
	for _, n := range b.Realm.Params.Nodes {
		if rrealm.Boundary(b.Realm.Params, n.Node) {
			from = append(from, int64(n.Node))
		}
	}
	r, err := realm.BindRules(openSource{Source: s, from: from}, b.Realm.Params, "dev")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// grantEntry is the amount and offered_amount of c's kill entry of a business.
func (v *env) grantEntry(t *testing.T, c int64, business string) (int64, int64) {
	t.Helper()
	var amount, offered int64
	if err := v.f.Pool.QueryRow(context.Background(), `SELECT amount, offered_amount FROM cultivation_entries
		WHERE character_id = $1 AND business_type = 'KILL_SETTLEMENT' AND business_id = $2`, c, business).
		Scan(&amount, &offered); err != nil {
		t.Fatalf("entry %s: %v", business, err)
	}
	return amount, offered
}

// reconciles asserts the ledger identity for c.
func (v *env) reconciles(t *testing.T, c int64, step string) {
	t.Helper()
	if p, h := v.posted(t, c), v.held(t, c); p != h {
		t.Fatalf("%s: entries sum to %d, passed requirements + in-node cultivation = %d", step, p, h)
	}
}

// requiredFrom sums the requirements of nodes from..to−1.
func (v *env) requiredFrom(t *testing.T, from, to build.Node) int64 {
	t.Helper()
	var sum int64
	for n := from; n < to; n++ {
		req, err := rrealm.Required(v.rules.Params, n)
		if err != nil {
			t.Fatal(err)
		}
		sum += req
	}
	return sum
}

// grantWants posts a grant and checks its amount, offered amount and event.
func (v *env) grantWants(t *testing.T, business string, offered, amount int64) {
	t.Helper()
	p := v.credit(t, char, offered, business)
	if a, o := v.grantEntry(t, char, business); a != amount || o != offered {
		t.Fatalf("%s: entry amount %d offered %d, want %d and %d", business, a, o, amount, offered)
	}
	if len(p.Events) == 0 || p.Events[0].Name != realm.EventCultivationChanged || intField(p.Events[0], "amount") != amount {
		t.Fatalf("%s: cultivation event %+v, want amount %d", business, p.Events, amount)
	}
	v.reconciledBy(t, char, business)
}

// breakthroughWants breaks through from node and checks the spend's event.
func (v *env) breakthroughWants(t *testing.T, node build.Node) {
	t.Helper()
	req := v.requiredFrom(t, node, node+1)
	before := len(v.events.named(realm.EventCultivationChanged))
	id := "bt" + string(rune('a'+int(node)))
	if r := v.breakthrough(t, char, id, uint32(node+1)); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("breakthrough from %d: %v %v", node, r.GetResult(), r.GetErrorCode())
	}
	evs := v.events.named(realm.EventCultivationChanged)[before:]
	if len(evs) != 1 || !spendEvent(evs[0], req, int64(node)) || evs[0].Account != acct || evs[0].RequestID != id {
		t.Fatalf("breakthrough from %d: cultivation events %+v", node, evs)
	}
	v.reconciledBy(t, char, id)
}

func spendEvent(ev telemetry.Event, req, node int64) bool {
	source := ""
	for _, f := range ev.Fields {
		if f.Key == "source" {
			source = f.Str
		}
	}
	return source == string(realm.SpendSource) && intField(ev, "amount") == -req && intField(ev, "base_amount") == 0 &&
		intField(ev, "before") == req && intField(ev, "after") == 0 && intField(ev, "node_before") == node &&
		intField(ev, "node_after") == node+1
}

func TestCultivationLedgerReconciles(t *testing.T) {
	v := newEnv(t, allOpen(t))
	params := v.rules.Params
	last := build.Node(len(params.Nodes))
	wasted := int64(0)
	// Not capped: inside a node, then across minor nodes.
	v.grantWants(t, "a", 30, 30)
	v.grantWants(t, "b", 1000+1500, 1000+1500)
	// Capped at the first boundary (炼气圆满), then fully capped there.
	node, cult := v.progress(t, char)
	toBoundary := v.requiredFrom(t, build.Node(node), 5) - cult
	v.grantWants(t, "c", toBoundary+700, toBoundary)
	v.grantWants(t, "d", 10, 0)
	wasted += 700 + 10
	// Every later boundary: capped grant, then the breakthrough's spend.
	for n := build.Node(4); n < last; n++ {
		if !rrealm.Boundary(params, n) {
			continue
		}
		if n > 4 {
			node, cult = v.progress(t, char)
			need := v.requiredFrom(t, build.Node(node), n+1) - cult
			v.grantWants(t, "to"+string(rune('a'+int(n))), need+123, need)
			wasted += 123
		}
		v.breakthroughWants(t, n)
	}
	// Capped at the last node, then fully capped there.
	node, cult = v.progress(t, char)
	need := v.requiredFrom(t, build.Node(node), last) - cult
	v.grantWants(t, "last", need+999, need)
	v.grantWants(t, "after-last", 5, 0)
	wasted += 999 + 5
	if n, c := v.progress(t, char); build.Node(n) != last || c != 0 {
		t.Fatalf("end at node %d with %d, want the last node %d with 0", n, c, last)
	}
	if got := v.int(t, `SELECT sum(offered_amount - amount) FROM cultivation_entries WHERE character_id = $1`, char); got != wasted {
		t.Errorf("offered − posted = %d, want the capped %d", got, wasted)
	}
	if n := v.int(t, `SELECT count(*) FROM cultivation_entries WHERE character_id = $1 AND business_type = 'BREAKTHROUGH'
		AND offered_amount <> amount`, char); n != 0 {
		t.Errorf("%d spend entries offer something other than their amount", n)
	}
	if len(v.events.refused) != 0 {
		t.Errorf("registry refused events: %v", v.events.refused)
	}
}

// ISS-285: the spend's event carries the account's test mark like the
// breakthrough's arrival.
func TestBreakthroughSpendEventTestMark(t *testing.T) {
	for _, test := range []bool{false, true} {
		v := newEnv(t, rulesFor(t, "dev"))
		v.exec(t, `UPDATE accounts SET is_test = $2 WHERE account_id = $1`, acct, test)
		v.atPerfection(t, char)
		before := len(v.events.named(realm.EventCultivationChanged))
		if r := v.breakthrough(t, char, "b1", 5); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Fatalf("test=%v breakthrough: %v", test, r.GetErrorCode())
		}
		evs := v.events.named(realm.EventCultivationChanged)[before:]
		if len(evs) != 1 || evs[0].TestMarked != test || evs[0].Account != acct || evs[0].Character != char {
			t.Fatalf("test=%v cultivation events %+v", test, evs)
		}
	}
}
