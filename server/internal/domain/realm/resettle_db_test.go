package realm_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-B09c a) (总指挥 2026-12-15): when a lowered threshold settles a
// character again and the boundary or the last node cuts cultivation off,
// the cut is an ADJUST entry with reason THRESHOLD_RESETTLE, so the ledger
// still reconciles under the new thresholds. Both resettles write it: the
// Reader's (on the next read) and the breakthrough's (before it spends).

// adjustRow is a THRESHOLD_RESETTLE entry of a character.
type adjustRow struct {
	amount, offered, base, before, after int64
	nodeBefore, nodeAfter                int
	class, leg                           string
}

func (v *env) adjusts(t *testing.T, c int64) []adjustRow {
	t.Helper()
	rows, err := v.f.Pool.Query(context.Background(), `SELECT amount, offered_amount, base_amount, before, after,
		node_before, node_after, source_class, leg FROM cultivation_entries
		WHERE character_id = $1 AND business_type = 'THRESHOLD_RESETTLE' ORDER BY entry_id`, c)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []adjustRow
	for rows.Next() {
		var r adjustRow
		if err := rows.Scan(&r.amount, &r.offered, &r.base, &r.before, &r.after, &r.nodeBefore, &r.nodeAfter,
			&r.class, &r.leg); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// reconciledBy checks the ledger identity both by hand and through
// Rules.Reconcile (the tool entry), under the env's current rules.
func (v *env) reconciledBy(t *testing.T, c int64, step string) {
	t.Helper()
	v.reconciles(t, c, step)
	var rec realm.Reconciliation
	var err error
	if rec, err = v.rules.Reconcile(context.Background(), v.f.Pool, c); err != nil {
		t.Fatalf("%s: Reconcile: %v", step, err)
	}
	if rec.Legacy || !rec.OK() || rec.Posted != v.posted(t, c) || rec.Held != v.held(t, c) {
		t.Fatalf("%s: Reconcile %+v, want posted %d = held %d, not legacy", step, rec, v.posted(t, c), v.held(t, c))
	}
}

// Reader path: 炼气圆满 lowered from 3500 to 2000 with 3000 held; the next
// read caps it at 2000 and writes −1000.
func TestReaderResettleAdjustReconciles(t *testing.T) {
	base := rulesFor(t, "dev")
	v := newEnv(t, base)
	v.credit(t, char, 1000+1500+2000+3000, "d1") // node 4 with 3000 of 3500
	v.reconciledBy(t, char, "before the change")
	lowered := withRequired(t, base, 4, 2000)
	st, err := newReader(t, v, lowered).State(context.Background(), char)
	if err != nil || st.Node != 4 || st.Cultivation != 2000 {
		t.Fatalf("state after the lowered boundary %+v %v, want node 4 with 2000", st, err)
	}
	got := v.adjusts(t, char)
	want := adjustRow{amount: -1000, offered: -1000, base: 0, before: 3000, after: 2000, nodeBefore: 4, nodeAfter: 4,
		class: realm.AdjustClass, leg: "char:11:resettle"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("adjust entries %+v, want [%+v]", got, want)
	}
	v.rules = lowered
	v.reconciledBy(t, char, "after the resettle")
	if _, err := newReader(t, v, lowered).State(context.Background(), char); err != nil || len(v.adjusts(t, char)) != 1 {
		t.Fatalf("a second read adjusted again (%v): %+v", err, v.adjusts(t, char))
	}
}

// Breakthrough path: the same lowered boundary, but the breakthrough is the
// first to settle; it adjusts, then spends the new requirement.
func TestBreakthroughResettleAdjustReconciles(t *testing.T) {
	base := rulesFor(t, "dev")
	lowered := withRequired(t, base, 4, 2000)
	v := newEnv(t, lowered) // the executor runs the lowered thresholds
	v.rules = base
	v.credit(t, char, 1000+1500+2000+3000, "d1") // posted under the old ones
	v.rules = lowered
	if r := v.breakthrough(t, char, "b1", 5); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("breakthrough: %v %v", r.GetResult(), r.GetErrorCode())
	}
	got := v.adjusts(t, char)
	want := adjustRow{amount: -1000, offered: -1000, base: 0, before: 3000, after: 2000, nodeBefore: 4, nodeAfter: 4,
		class: realm.AdjustClass, leg: "char:11:resettle"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("adjust entries %+v, want [%+v]", got, want)
	}
	if s := v.spends(t, char); len(s) != 1 || s[0].amount != -2000 || s[0].before != 2000 {
		t.Fatalf("spend entries %+v, want one of −2000 from 2000", s)
	}
	v.reconciledBy(t, char, "after the breakthrough")
}

// b) Rows written before 00042 are legacy: Reconcile reports the character
// as legacy and does not judge it.
func TestReconcileSkipsLegacy(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	v.credit(t, char, 30, "d1")
	v.exec(t, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount, multipliers,
		before, after, node_before, node_after, business_type, business_id, leg, source_class, request_id, root_event_id,
		config_hash, created_at, legacy) VALUES (9, $1, 500, 500, 500, '{}', 0, 500, 1, 1, 'KILL_SETTLEMENT', 'old',
		'char:11:kill', 'NATURAL', 'old', 'old', 'c', $2, true)`, char, t0)
	rec, err := v.rules.Reconcile(context.Background(), v.f.Pool, char)
	if err != nil || !rec.Legacy || !rec.OK() {
		t.Fatalf("legacy character: %+v %v, want Legacy and OK", rec, err)
	}
	clean, err := v.rules.Reconcile(context.Background(), v.f.Pool, other)
	if err != nil || clean.Legacy || !clean.OK() {
		t.Fatalf("character without entries: %+v %v", clean, err)
	}
}
