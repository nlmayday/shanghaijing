package realm_test

import (
	"context"
	"slices"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-408 (总指挥 2026-12-31, choice a: the GM path only): SetTestRealmNode
// resets the bag and the character warehouse to the free capacity of the
// target node plus the paid slots (derived as stored − free at the current
// node), clears the breakthrough bonus records above the target, refuses a
// negative derived paid count and a shrink over occupied slots, and below
// the node where manuals open resets the manual state; any lowering fits
// the skill bar to the target node.

// caps is the bag and character warehouse capacity of char.
func (g *gmEnv) caps(t *testing.T) [2]int64 {
	t.Helper()
	return [2]int64{g.capacity(t, bag), g.capacity(t, wh)}
}

func (g *gmEnv) bonusMarks(t *testing.T) []int64 {
	t.Helper()
	rows, err := g.f.Pool.Query(context.Background(), `SELECT unnest(breakthrough_bonus_applied)::bigint
		FROM character_progress WHERE character_id = $1 ORDER BY 1`, char)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func (g *gmEnv) mustSet(t *testing.T, req string, node uint32) {
	t.Helper()
	if _, err := g.set(char, req, node); err != nil {
		t.Fatalf("set %d (%s): %v", node, req, err)
	}
}

func wantCaps(t *testing.T, what string, got [2]int64, b, w int64) {
	t.Helper()
	if got != [2]int64{b, w} {
		t.Fatalf("%s: bag %d warehouse %d, want %d and %d", what, got[0], got[1], b, w)
	}
}

// ① Raising and lowering move both containers to the free capacity of the
// target (bag 60 + 10 at 5, 9, 13; warehouse 120 + 20), and lowering
// clears the bonus records above the target only.
func TestGMSetRealmNodeResetsCapacity(t *testing.T) {
	g := newGMEnv(t, true)
	g.atPerfection(t, char)
	if r := g.breakthrough(t, char, "bt-1", 5); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("breakthrough %v", r)
	}
	wantCaps(t, "after breakthrough", g.caps(t), 70, 140)
	g.mustSet(t, "gm-c1", 13)
	wantCaps(t, "raised to 13", g.caps(t), 90, 180)
	if m := g.bonusMarks(t); !slices.Equal(m, []int64{5}) {
		t.Fatalf("marks %v after raising, want [5]", m)
	}
	g.mustSet(t, "gm-c2", 9)
	wantCaps(t, "lowered to 9", g.caps(t), 80, 160)
	g.mustSet(t, "gm-c3", 5)
	wantCaps(t, "lowered to 5", g.caps(t), 70, 140)
	if m := g.bonusMarks(t); !slices.Equal(m, []int64{5}) {
		t.Fatalf("marks %v at 5, want [5]", m)
	}
	g.mustSet(t, "gm-c4", 2)
	wantCaps(t, "lowered to 2", g.caps(t), 60, 120)
	if m := g.bonusMarks(t); len(m) != 0 {
		t.Fatalf("marks %v at 2, want none", m)
	}
	if n := g.int(t, `SELECT count(*) FROM gm_realm_node_sets WHERE character_id = $1`, char); n != 4 {
		t.Fatalf("%d audit rows, want 4", n)
	}
}

// ② Paid slots stay on top: stored − free at the current node carries
// over to the target.
func TestGMSetRealmNodeKeepsPaidSlots(t *testing.T) {
	g := newGMEnv(t, true)
	g.mustSet(t, "gm-p1", 5)
	g.exec(t, `UPDATE containers SET capacity = capacity + 5, version = version + 1 WHERE container_id = $1`, bag)
	g.exec(t, `UPDATE containers SET capacity = capacity + 7, version = version + 1 WHERE container_id = $1`, wh)
	g.mustSet(t, "gm-p2", 2)
	wantCaps(t, "lowered with paid", g.caps(t), 65, 127)
	g.mustSet(t, "gm-p3", 9)
	wantCaps(t, "raised with paid", g.caps(t), 85, 167)
}

// ② A stored capacity below the free capacity of the current node (paid
// would be negative) or above the configured limit is refused and nothing
// moves.
func TestGMSetRealmNodeRefusesInconsistentCapacity(t *testing.T) {
	for _, tc := range []struct {
		name     string
		capacity int64
	}{{"below free", 50}, {"above limit", 125}} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGMEnv(t, true)
			g.exec(t, `UPDATE containers SET capacity = $2, version = version + 1 WHERE container_id = $1`, bag, tc.capacity)
			before := g.assetFacts(t)
			_, err := g.set(char, "gm-n1", 5)
			wantGMCode(t, tc.name, err, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE)
			if n, _ := g.progress(t, char); n != 1 {
				t.Fatalf("node %d after refusal", n)
			}
			if after := g.assetFacts(t); after != before {
				t.Fatalf("asset facts moved: %v → %v", before, after)
			}
			if n := g.int(t, `SELECT count(*) FROM gm_realm_node_sets`); n != 0 {
				t.Fatalf("%d audit rows after refusal", n)
			}
		})
	}
}

func (g *gmEnv) putItem(t *testing.T, id, container int64, kind string, slot int) {
	t.Helper()
	g.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES ($1, 'STACK', 'mat_x', 1, 'UNBOUND', 'TEST', 'test:iss408', $2, $3, $2, $4, $5, $6, $6)`,
		id, kind, container, slot, char, t0)
}

// ③ Shrinking under an occupied slot is refused (BAG_FULL for the bag,
// WAREHOUSE_FULL for the warehouse); nothing moves. An item inside the
// new capacity does not block.
func TestGMSetRealmNodeRefusesShrinkOverItems(t *testing.T) {
	g := newGMEnv(t, true)
	g.mustSet(t, "gm-s1", 5)
	g.putItem(t, 9001, bag, "BAG", 59)
	g.putItem(t, 9002, bag, "BAG", 65)
	before := g.assetFacts(t)
	_, err := g.set(char, "gm-s2", 2)
	wantGMCode(t, "bag", err, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if after := g.assetFacts(t); after != before {
		t.Fatalf("asset facts moved: %v → %v", before, after)
	}
	if n, _ := g.progress(t, char); n != 5 {
		t.Fatalf("node %d after refusal", n)
	}
	if s := g.int(t, `SELECT slot FROM items WHERE item_id = 9002`); s != 65 {
		t.Fatalf("item moved to slot %d", s)
	}
	g.exec(t, `UPDATE items SET slot = 3, version = version + 1 WHERE item_id = 9002`)
	g.putItem(t, 9003, wh, "CHAR_WAREHOUSE", 130)
	_, err = g.set(char, "gm-s3", 2)
	wantGMCode(t, "warehouse", err, pb.ErrorCode_ERROR_CODE_WAREHOUSE_FULL)
	wantCaps(t, "after warehouse refusal", g.caps(t), 70, 140)
	g.exec(t, `UPDATE items SET slot = 4, version = version + 1 WHERE item_id = 9003`)
	g.mustSet(t, "gm-s4", 2)
	wantCaps(t, "after clearing", g.caps(t), 60, 120)
}

// ④ After lowering, the test character breaks through again and earns the
// first-time capacity again; everything that breakthrough emits carries
// the test mark and the account, and no live item the character holds is
// unmarked (ISS-407).
func TestGMLoweredTestCharacterReEarnsMarked(t *testing.T) {
	g := newGMEnv(t, true)
	g.atPerfection(t, char)
	if r := g.breakthrough(t, char, "bt-1", 5); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("breakthrough %v", r)
	}
	g.mustSet(t, "gm-m1", 4)
	wantCaps(t, "lowered to 4", g.caps(t), 60, 120)
	g.credit(t, char, 3500, "again")
	g.clk.Advance(time.Minute)
	mark := len(g.events.evs)
	if r := g.breakthrough(t, char, "bt-2", 5); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("second breakthrough %v", r)
	}
	wantCaps(t, "re-earned", g.caps(t), 70, 140)
	if m := g.bonusMarks(t); !slices.Equal(m, []int64{5}) {
		t.Fatalf("marks %v, want [5]", m)
	}
	evs := g.events.evs[mark:]
	if len(evs) == 0 {
		t.Fatal("second breakthrough emitted nothing")
	}
	for _, ev := range evs {
		if !ev.TestMarked || ev.Account != acct {
			t.Fatalf("event %s test %v account %d, want marked and %d", ev.Name, ev.TestMarked, ev.Account, acct)
		}
	}
	if n := g.int(t, `SELECT count(*) FROM items WHERE owner_character_id = $1 AND NOT test_marked
		AND location NOT IN ('CONSUMED', 'DESTROYED')`, char); n != 0 {
		t.Fatalf("%d unmarked live items", n)
	}
}

type loadoutRow struct {
	manual, free string
	bar          []string
	trial        bool
	cooldown     *time.Time
	version      int64
}

func (g *gmEnv) loadout(t *testing.T) loadoutRow {
	t.Helper()
	var r loadoutRow
	if err := g.f.Pool.QueryRow(context.Background(), `SELECT manual_id, skill_bar, trial_used, free_switch_realm,
		switch_cooldown_until, version FROM character_skill_loadouts WHERE character_id = $1`, char).
		Scan(&r.manual, &r.bar, &r.trial, &r.free, &r.cooldown, &r.version); err != nil {
		t.Fatal(err)
	}
	return r
}

// ⑥⑦ Lowering to the node manuals open at (3 for qmj: the lowest unlock
// node of its manual skills) keeps the manual state and clears only the
// bar slots of skills locked at the target; lowering below it resets the
// manual to the class's first, the trial, the free switch and the
// cooldown, and fits the bar again.
func TestGMSetRealmNodeResetsManualBelowOpenNode(t *testing.T) {
	g := newGMEnv(t, true)
	until := t0.Add(time.Hour)
	g.exec(t, `INSERT INTO character_skill_loadouts (character_id, manual_id, skill_bar, trial_used, free_switch_realm,
		switch_cooldown_until, version, updated_at) VALUES ($1, 'qmj_qing', $2, true, 'zhuji', $3, 3, $4)`,
		char, []string{"qmj_a1", "qmj_q1", "qmj_q2"}, until, t0)
	g.mustSet(t, "gm-l1", 5)
	if r := g.loadout(t); r.manual != "qmj_qing" || !slices.Equal(r.bar, []string{"qmj_a1", "qmj_q1", "qmj_q2"}) {
		t.Fatalf("raising changed the loadout: %+v", r)
	}
	g.mustSet(t, "gm-l2", 3)
	r := g.loadout(t)
	if r.manual != "qmj_qing" || !r.trial || r.free != "zhuji" || r.cooldown == nil || !r.cooldown.Equal(until) {
		t.Fatalf("at the open node the manual state changed: %+v", r)
	}
	if !slices.Equal(r.bar, []string{"qmj_a1", "qmj_q1"}) || r.version <= 3 {
		t.Fatalf("bar %v version %d at 3, want [qmj_a1 qmj_q1] and a new version", r.bar, r.version)
	}
	g.mustSet(t, "gm-l3", 2)
	r = g.loadout(t)
	if r.manual != "qmj_sha" || r.trial || r.free != "" || r.cooldown != nil {
		t.Fatalf("below the open node the manual state stayed: %+v", r)
	}
	if !slices.Equal(r.bar, []string{"qmj_a1"}) {
		t.Fatalf("bar %v at 2, want [qmj_a1]", r.bar)
	}
}
