package tutorial_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
)

// ISS-223 (总指挥 2026-12-28): the elite-warning tutorial no longer starts
// when node 3 unlocks; it starts the first time the character becomes the
// target of a monster's warned heavy cast (the world's trigger fact
// HEAVY_WINDUP_TARGETED), once only: its progress row records it, so a
// second windup starts nothing.

var windup = tutorial.Fact{Kind: tutorial.TriggerHeavyWindup}

func TestEliteWarningNotOnNodeUnlock(t *testing.T) {
	v := newEnv(t, 20)
	v.completeForced(t, char1, acct)
	v.exec(t, `INSERT INTO character_progress (character_id, realm_node, updated_at) VALUES ($1, 3, $2)`, char1, t0)
	st := v.enter(t, char1, acct)
	if st.Update.GetFlowId() != "tut_compare" {
		t.Fatalf("first optional at node 3 %v, want tut_compare (elite warning waits for a heavy windup)", st.Update)
	}
	if !slices.Equal(st.Watch.Triggers, []string{tutorial.TriggerHeavyWindup}) {
		t.Fatalf("watch triggers %v, want the heavy windup", st.Watch.Triggers)
	}
}

func TestEliteWarningOnFirstHeavyWindupOnly(t *testing.T) {
	v := newEnv(t, 20)
	v.completeForced(t, char1, acct)
	if _, changed := v.record(t, char1, acct, windup); changed {
		t.Fatal("heavy windup before node 3 started a tutorial")
	}
	v.exec(t, `INSERT INTO character_progress (character_id, realm_node, updated_at) VALUES ($1, 3, $2)`, char1, t0)
	v.enter(t, char1, acct) // tut_compare starts
	st, changed := v.record(t, char1, acct, windup)
	if !changed || st.Update.GetFlowId() != "tut_elite_warning" || st.Watch.Action != "HEAVY_HIT_DODGED" {
		t.Fatalf("first heavy windup: changed %v, update %v watch %+v", changed, st.Update, st.Watch)
	}
	if len(st.Watch.Triggers) != 0 {
		t.Fatalf("trigger still pending after it fired: %v", st.Watch.Triggers)
	}
	if _, changed := v.record(t, char1, acct, windup); changed {
		t.Fatal("second heavy windup changed the tutorial")
	}
	st, changed = v.record(t, char1, acct, tutorial.Fact{Kind: tutorial.PanelAction, Ref: "HEAVY_HIT_DODGED"})
	if !changed || st.Update.GetFlowId() != "tut_compare" {
		t.Fatalf("after the dodge: changed %v, update %v (want tut_compare back)", changed, st.Update)
	}
	if _, changed := v.record(t, char1, acct, windup); changed {
		t.Fatal("heavy windup after the elite warning finished started it again")
	}
	if n := v.int(t, `SELECT count(*) FROM tutorial_progress WHERE character_id = $1 AND tutorial_id = 'tut_elite_warning'`,
		char1); n != 1 {
		t.Fatalf("%d elite warning rows, want 1", n)
	}
}
