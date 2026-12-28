package tutorial_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"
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

// 插队（总指挥 2026-12-28）：属性比较教学进行中、已经有进度时遇到第一次重击前摇，精英预警插到前面显示；
// 精英预警关掉（躲开或单项跳过）以后，属性比较接着显示，进度不丢：步骤、显示内容和进度行都和插队前一样。
func TestEliteWarningCutsInAndCompareResumes(t *testing.T) {
	for _, closer := range []string{"dodge", "skip"} {
		t.Run(closer, func(t *testing.T) {
			v := newEnv(t, 20)
			v.completeForced(t, char1, acct)
			v.exec(t, `INSERT INTO character_progress (character_id, realm_node, updated_at) VALUES ($1, 3, $2)`, char1, t0)
			before := v.enter(t, char1, acct)
			if before.Update.GetFlowId() != "tut_compare" {
				t.Fatalf("before the cut-in %v, want tut_compare", before.Update)
			}
			row := v.progress(t, char1, "tut_compare")
			v.clk.Advance(time.Minute) // progress the cut-in reset would carry a new time
			if st, changed := v.record(t, char1, acct, windup); !changed || st.Update.GetFlowId() != "tut_elite_warning" {
				t.Fatalf("cut-in: changed %v update %v", changed, st.Update)
			}
			v.clk.Advance(time.Minute)
			after := v.closeElite(t, closer)
			if !proto.Equal(after.Update, before.Update) || after.Watch.Step != before.Watch.Step ||
				after.Watch.Action != before.Watch.Action {
				t.Fatalf("after the elite warning %v watch %+v, want %v watch %+v", after.Update, after.Watch,
					before.Update, before.Watch)
			}
			if got := v.progress(t, char1, "tut_compare"); got != row {
				t.Fatalf("compare progress after the cut-in %+v, want %+v", got, row)
			}
			if _, changed := v.record(t, char1, acct, tutorial.Fact{Kind: tutorial.PanelAction, Ref: "ITEM_COMPARE"}); !changed {
				t.Fatal("the resumed compare tutorial does not complete")
			}
		})
	}
}

// closeElite ends the active elite warning by a dodge or an item skip and
// returns the tutorial shown after it.
func (v *env) closeElite(t *testing.T, how string) tutorial.State {
	t.Helper()
	if how == "skip" {
		if r := v.command(t, char1, acct, "s-elite", pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_SKIP_ITEM,
			"tut_elite_warning"); !r.GetAccepted() {
			t.Fatalf("elite warning skip %v", r)
		}
		return v.enter(t, char1, acct)
	}
	st, changed := v.record(t, char1, acct, tutorial.Fact{Kind: tutorial.PanelAction, Ref: "HEAVY_HIT_DODGED"})
	if !changed {
		t.Fatal("the dodge did not finish the elite warning")
	}
	return st
}

// progress is character c's progress row of flow id.
func (v *env) progress(t *testing.T, c int64, id string) tutorialdb.Row {
	t.Helper()
	r, found, err := tutorialdb.Get(context.Background(), v.f.Pool, c, id, false)
	if err != nil || !found {
		t.Fatalf("progress %d %s: found %v, %v", c, id, found, err)
	}
	return r
}
