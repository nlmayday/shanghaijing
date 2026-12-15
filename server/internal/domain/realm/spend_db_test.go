package realm_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// P2-B09b (ISS-308②, 总指挥 2026-12-15): the breakthrough spends the
// boundary's cultivation through a negative cultivation entry, so the
// ledger reconciles: everything posted minus everything spent equals the
// character's cultivation now.

// spendRow is the BREAKTHROUGH entry of a character.
type spendRow struct {
	amount, base, before, after int64
	nodeBefore, nodeAfter       int
	businessID, leg, class, req string
}

func (v *env) spends(t *testing.T, c int64) []spendRow {
	t.Helper()
	rows, err := v.f.Pool.Query(context.Background(), `SELECT amount, base_amount, before, after, node_before, node_after,
		business_id, leg, source_class, request_id FROM cultivation_entries
		WHERE character_id = $1 AND business_type = 'BREAKTHROUGH' ORDER BY entry_id`, c)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []spendRow
	for rows.Next() {
		var r spendRow
		if err := rows.Scan(&r.amount, &r.base, &r.before, &r.after, &r.nodeBefore, &r.nodeAfter, &r.businessID,
			&r.leg, &r.class, &r.req); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// posted is the sum of every cultivation entry of c (grants positive,
// spends negative).
func (v *env) posted(t *testing.T, c int64) int64 {
	t.Helper()
	return v.int(t, `SELECT coalesce(sum(amount), 0) FROM cultivation_entries WHERE character_id = $1`, c)
}

// held is c's cultivation now on the ledger's scale: a minor node's
// requirement stays counted once the node is passed (minor nodes advance
// by the threshold, they do not spend), the boundaries' requirements were
// spent by the breakthrough entries, plus the cultivation inside the node.
func (v *env) held(t *testing.T, c int64) int64 {
	t.Helper()
	node, cult := v.progress(t, c)
	total := cult
	for n := build.Node(1); n < build.Node(node); n++ {
		if rrealm.Boundary(v.rules.Params, n) {
			continue
		}
		req, err := rrealm.Required(v.rules.Params, n)
		if err != nil {
			t.Fatal(err)
		}
		total += req
	}
	return total
}

func TestBreakthroughWritesSpendEntry(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	for i, amount := range []int64{1000, 1500, 2000, 3500} {
		v.credit(t, char, amount, "k"+string(rune('a'+i)))
	}
	if got, want := v.posted(t, char), v.held(t, char); got != want || want != 8000 {
		t.Fatalf("before the breakthrough: posted %d, held %d, want 8000", got, want)
	}
	if r := v.breakthrough(t, char, "b1", 5); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("breakthrough: %v %v", r.GetResult(), r.GetErrorCode())
	}
	got := v.spends(t, char)
	want := spendRow{amount: -3500, base: 0, before: 3500, after: 0, nodeBefore: 4, nodeAfter: 5,
		businessID: "b1", leg: "char:11:breakthrough", class: "SINK", req: "b1"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("spend entries %+v, want [%+v]", got, want)
	}
	if p, h := v.posted(t, char), v.held(t, char); p != h || p != 4500 {
		t.Fatalf("after the breakthrough: posted %d, held %d, want 4500", p, h)
	}
	v.credit(t, char, 100, "after")
	if p, h := v.posted(t, char), v.held(t, char); p != h || p != 4600 {
		t.Fatalf("after a later grant: posted %d, held %d, want 4600", p, h)
	}
	if again := v.breakthrough(t, char, "b1", 5); again.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS ||
		len(v.spends(t, char)) != 1 {
		t.Fatalf("resend: %v, %d spend entries", again.GetResult(), len(v.spends(t, char)))
	}
	if len(v.events.refused) != 0 {
		t.Errorf("registry refused events: %v", v.events.refused)
	}
}

// A refused or rolled-back breakthrough spends nothing.
func TestBreakthroughSpendOnlyOnCommit(t *testing.T) {
	off := newEnv(t, rulesFor(t, "production"))
	off.atPerfection(t, char)
	if r := off.breakthrough(t, char, "b-off", 5); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("breakthrough with the switch off")
	}
	if n := len(off.spends(t, char)); n != 0 {
		t.Fatalf("refused breakthrough wrote %d spend entries", n)
	}
	v := newEnv(t, rulesFor(t, "dev"))
	v.atPerfection(t, char)
	v.failAt = true
	if r := v.breakthrough(t, char, "b1", 5); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("breakthrough through a failed commit")
	}
	if n := len(v.spends(t, char)); n != 0 {
		t.Fatalf("rolled-back breakthrough left %d spend entries", n)
	}
}

// ISS-285: progress.node.reached of a breakthrough carries the test mark
// of the character's account, read by account (not from the world).
func TestBreakthroughArrivalTestMark(t *testing.T) {
	for _, test := range []bool{false, true} {
		v := newEnv(t, rulesFor(t, "dev"))
		v.exec(t, `UPDATE accounts SET is_test = $2 WHERE account_id = $1`, acct, test)
		v.atPerfection(t, char)
		before := len(v.events.named(realm.EventNodeReached))
		if r := v.breakthrough(t, char, "b1", 5); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Fatalf("test=%v breakthrough: %v", test, r.GetErrorCode())
		}
		evs := v.events.named(realm.EventNodeReached)[before:]
		if len(evs) != 1 || evs[0].TestMarked != test || evs[0].Account != acct || intField(evs[0], "node_id") != 5 {
			t.Fatalf("test=%v node.reached %+v", test, evs)
		}
	}
}
