package realm_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// A cultivation entry records its source, base amount, multiplier zones
// (all 1 in P2: {}), budget account and before/after values.
func TestCreditWritesTheEntry(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	p := v.credit(t, char, 30, "d1")
	if p.Before != 0 || p.After != 30 || p.NodeBefore != 1 || p.NodeAfter != 1 {
		t.Fatalf("posted %+v", p)
	}
	var amount, base, before, after, nb, na int64
	var mult []byte
	var budget *string
	var cls string
	err := v.f.Pool.QueryRow(context.Background(), `SELECT amount, base_amount, multipliers, budget_account, before, after,
		node_before, node_after, source_class FROM cultivation_entries WHERE character_id = $1`, char).
		Scan(&amount, &base, &mult, &budget, &before, &after, &nb, &na, &cls)
	if err != nil {
		t.Fatal(err)
	}
	var zones map[string]any
	if err := json.Unmarshal(mult, &zones); err != nil || len(zones) != 0 {
		t.Errorf("multipliers %s, want {}", mult)
	}
	if amount != 30 || base != 30 || budget != nil || before != 0 || after != 30 || nb != 1 || na != 1 || cls != "NATURAL" {
		t.Errorf("entry %d %d %v %d %d %d %d %s", amount, base, budget, before, after, nb, na, cls)
	}
	q, err := v.tryCredit(char, 5, "q1", rrealm.SourceQuest)
	if err != nil || q.After != 35 {
		t.Fatalf("quest credit: %+v %v", q, err)
	}
	if _, err := v.tryCredit(char, 5, "m1", rrealm.SourceMeditation); err == nil {
		t.Error("a source P2 does not post was accepted")
	}
	if _, err := v.tryCredit(char, 0, "z1", rrealm.SourceKill); err == nil {
		t.Error("a zero amount was accepted")
	}
	if got := v.events.named(realm.EventCultivationChanged); len(p.Events) == 0 || p.Events[0].Name != realm.EventCultivationChanged {
		t.Errorf("no cultivation event in posted events %v (%d emitted)", p.Events, len(got))
	}
}

// Filling a minor node advances it with carry and records the arrival
// once, with the node's unlock IDs; the base stats follow the node table.
func TestCreditAdvancesMinorNodesOnce(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	p := v.credit(t, char, 1000+40, "d1")
	if p.NodeAfter != 2 || p.After != 40 || !slices.Equal(p.Reached, []build.Node{2}) {
		t.Fatalf("posted %+v, want node 2 with 40", p)
	}
	if n, c := v.progress(t, char); n != 2 || c != 40 {
		t.Fatalf("stored node %d cultivation %d", n, c)
	}
	if v.reachedCount(t, char, 2) != 1 {
		t.Fatal("node 2 not recorded once")
	}
	unlocks := v.int(t, `SELECT jsonb_array_length(e->'unlock_ids') FROM character_progress,
		jsonb_array_elements(node_reached) e WHERE character_id = $1 AND (e->>'node')::int = 2`, char)
	if unlocks != int64(len(v.rules.Unlocks(2))) || unlocks == 0 {
		t.Errorf("node 2 arrival has %d unlock ids, want %d", unlocks, len(v.rules.Unlocks(2)))
	}
	var reached int
	for _, ev := range p.Events {
		if ev.Name == realm.EventNodeReached {
			reached++
			if f := intField(ev, "node_id"); f != 2 {
				t.Errorf("node.reached node_id %d", f)
			}
		}
	}
	if reached != 1 {
		t.Errorf("%d node.reached events, want 1", reached)
	}
	// The node is never reached twice, even if the row were moved back.
	v.exec(t, `UPDATE character_progress SET realm_node = 1, cultivation = 0 WHERE character_id = $1`, char)
	again := v.credit(t, char, 1000, "d2")
	if len(again.Reached) != 0 || v.reachedCount(t, char, 2) != 1 {
		t.Errorf("node 2 reached again: %+v", again.Reached)
	}
}

// 炼气圆满 (node 4) never enters 筑基 by itself: the cultivation stops at
// the node's requirement.
func TestCreditStopsAtPerfection(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	p := v.credit(t, char, 50_000, "big")
	if p.NodeAfter != 4 || p.After != 3500 || !slices.Equal(p.Reached, []build.Node{2, 3, 4}) {
		t.Fatalf("posted %+v, want node 4 capped at 3500", p)
	}
	p = v.credit(t, char, 10, "more")
	if p.NodeAfter != 4 || p.After != 3500 || p.Before != 3500 {
		t.Fatalf("credit at perfection %+v", p)
	}
}

func TestBreakthroughRefusals(t *testing.T) {
	v := newEnv(t, rulesFor(t, "production")) // the switch is off outside dev and test
	v.atPerfection(t, char)
	if r := v.breakthrough(t, char, "b-off", 5); r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_REALM_BREAKTHROUGH_DISABLED {
		t.Fatalf("switch off: %v %v", r.GetResult(), r.GetErrorCode())
	}
	if n, _ := v.progress(t, char); n != 4 {
		t.Fatal("refused breakthrough moved the node")
	}
	w := newEnv(t, rulesFor(t, "dev"))
	w.credit(t, char, 1000+1500+2000+3499, "almost")
	if r := w.breakthrough(t, char, "b-low", 5); r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_REALM_CULTIVATION_INSUFFICIENT {
		t.Fatalf("not perfect: %v %v", r.GetResult(), r.GetErrorCode())
	}
	if r := w.breakthrough(t, other, "b-minor", 2); r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_REALM_CULTIVATION_INSUFFICIENT {
		t.Fatalf("minor node: %v %v", r.GetResult(), r.GetErrorCode())
	}
	w.credit(t, char, 1, "full")
	if r := w.breakthrough(t, char, "b-target", 6); r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION {
		t.Fatalf("wrong target: %v %v", r.GetResult(), r.GetErrorCode())
	}
	if w.capacity(t, bag) != 60 || w.capacity(t, wh) != 120 {
		t.Error("a refused breakthrough changed capacities")
	}
}

// BASE-B12 for 炼气 → 筑基: node 5, +10 bag and +20 warehouse slots in the
// same transaction, once; a resend returns the same result and adds
// nothing.
func TestBreakthroughAddsCapacityOnce(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	v.atPerfection(t, char)
	r := v.breakthrough(t, char, "b1", 5)
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("breakthrough: %v %v", r.GetResult(), r.GetErrorCode())
	}
	if n, c := v.progress(t, char); n != 5 || c != 0 {
		t.Fatalf("after breakthrough node %d cultivation %d", n, c)
	}
	if v.capacity(t, bag) != 70 || v.capacity(t, wh) != 140 {
		t.Fatalf("capacities %d/%d, want 70/140", v.capacity(t, bag), v.capacity(t, wh))
	}
	if caps := viewCapacities(r.GetViews()); caps["BAG"] != 70 || caps["CHAR_WAREHOUSE"] != 140 {
		t.Errorf("result views %v", caps)
	}
	if v.reachedCount(t, char, 5) != 1 || len(v.events.named(realm.EventNodeReached)) != 1 {
		t.Errorf("node 5 arrival recorded %d times, %d events", v.reachedCount(t, char, 5),
			len(v.events.named(realm.EventNodeReached)))
	}
	if len(v.events.refused) != 0 {
		t.Errorf("registry refused events: %v", v.events.refused)
	}
	again := v.breakthrough(t, char, "b1", 5)
	if again.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || v.capacity(t, bag) != 70 || v.capacity(t, wh) != 140 {
		t.Fatalf("resend: %v, capacities %d/%d", again.GetResult(), v.capacity(t, bag), v.capacity(t, wh))
	}
	if r := v.breakthrough(t, char, "b2", 6); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("a second breakthrough from node 5 succeeded")
	}
	if v.capacity(t, bag) != 70 || v.capacity(t, wh) != 140 {
		t.Error("capacities changed after the first breakthrough")
	}
}

// The node, the arrival and the capacities change in one transaction: a
// failed commit leaves all of them.
func TestBreakthroughIsOneTransaction(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	v.atPerfection(t, char)
	v.failAt = true
	if r := v.breakthrough(t, char, "b1", 5); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("breakthrough succeeded through a failed commit")
	}
	if n, c := v.progress(t, char); n != 4 || c != 3500 || v.capacity(t, bag) != 60 || v.capacity(t, wh) != 120 ||
		v.reachedCount(t, char, 5) != 0 {
		t.Fatalf("partial breakthrough: node %d cult %d caps %d/%d", n, c, v.capacity(t, bag), v.capacity(t, wh))
	}
}

// FR-REALM-002: the breakthrough locks only the character itself.
func TestBreakthroughDependsOnNobodyElse(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	v.atPerfection(t, char)
	v.atPerfection(t, other)
	if r := v.breakthrough(t, char, "b1", 5); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("breakthrough: %v", r.GetErrorCode())
	}
	if n, _ := v.progress(t, other); n != 4 || v.capacity(t, bag2) != 60 {
		t.Error("another character changed")
	}
}

// A lowered threshold settles the held cultivation again on the next read;
// a raised one never takes a reached node back.
func TestReaderSettlesAfterThresholdChange(t *testing.T) {
	base := rulesFor(t, "dev")
	v := newEnv(t, base)
	v.credit(t, char, 1000+800, "d1") // node 2 with 800
	rd := newReader(t, v, withRequired(t, base, 2, 500))
	st, err := rd.State(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	if st.Node != 3 || st.Cultivation != 300 || st.Required != 2000 {
		t.Fatalf("state after a lowered threshold %+v, want node 3 with 300 of 2000", st)
	}
	if n, c := v.progress(t, char); n != 3 || c != 300 || v.reachedCount(t, char, 3) != 1 {
		t.Fatalf("stored node %d cultivation %d", n, c)
	}
	raised := newReader(t, v, withRequired(t, base, 2, 5000))
	st, err = raised.State(context.Background(), char)
	if err != nil || st.Node != 3 {
		t.Fatalf("state after a raised threshold %+v %v, want node 3", st, err)
	}
}

// The read state: a new character is at node 1; Ready only at perfection
// with the switch on.
func TestReaderState(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	rd := newReader(t, v, v.rules)
	st, err := rd.State(context.Background(), char)
	if err != nil || st.Node != 1 || st.Cultivation != 0 || st.Required != 1000 || st.Ready || st.Enabled || st.NameKey == "" {
		t.Fatalf("new character state %+v %v", st, err)
	}
	if st.Next != 2 { // P2-C12b
		t.Fatalf("new character Next %d, want 2", st.Next)
	}
	v.atPerfection(t, char)
	st, err = rd.State(context.Background(), char)
	if err != nil || !st.Ready || !st.Enabled || st.Node != 4 || st.Version == 0 {
		t.Fatalf("perfection state %+v %v", st, err)
	}
	off := newReader(t, v, rulesFor(t, "production"))
	if st, _ := off.State(context.Background(), char); st.Ready || st.Enabled {
		t.Error("Ready or Enabled with the switch off")
	}
}

// Full (CultivationState.cultivation_full): a boundary whose requirement
// is met, whether the breakthrough entry is open or not; never below it.
func TestReaderStateFull(t *testing.T) {
	v := newEnv(t, rulesFor(t, "dev"))
	rd := newReader(t, v, v.rules)
	if st, err := rd.State(context.Background(), char); err != nil || st.Full {
		t.Fatalf("new character Full %+v %v", st, err)
	}
	v.atPerfection(t, char)
	if st, err := rd.State(context.Background(), char); err != nil || !st.Full {
		t.Fatalf("perfection with the switch on: Full false %+v %v", st, err)
	}
	off := newReader(t, v, rulesFor(t, "production"))
	if st, err := off.State(context.Background(), char); err != nil || !st.Full || st.Ready {
		t.Fatalf("perfection with the switch off: %+v %v (want Full, not Ready)", st, err)
	}
}

func newReader(t *testing.T, v *env, r realm.Rules) *realm.Reader {
	t.Helper()
	rd, err := realm.NewReader(realm.ReaderDeps{Pool: v.f.Pool, Rules: r, Clock: v.clk, IDs: v.ids, ConfigHash: cfg,
		Tests: accounts(v), Events: v.events})
	if err != nil {
		t.Fatal(err)
	}
	return rd
}

func withRequired(t *testing.T, r realm.Rules, node build.Node, req int64) realm.Rules {
	t.Helper()
	p := r.Params
	p.Nodes = slices.Clone(p.Nodes)
	p.Nodes[node-1].CultivationRequired = req
	r.Params = p
	return r
}

func viewCapacities(v *pb.AssetViewSync) map[string]uint32 {
	out := map[string]uint32{}
	for _, c := range v.GetContainers() {
		out[c.GetKind().String()[len("CONTAINER_KIND_"):]] = c.GetCapacity()
	}
	return out
}

func intField(ev telemetry.Event, key string) int64 {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f.Int
		}
	}
	return -1
}
