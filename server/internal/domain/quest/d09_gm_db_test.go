package quest_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// P2-D09 tests first: the GM quest state set (GM_SET_QUEST_STATE) moves a
// test account's quest only along the state machine's edges
// (05_technology/02 §10), each edge as its own command, and never touches
// a formal account's character.

// gmEnv is the quest environment with the GM command registered.
type gmEnv struct {
	*env
	gm *tx.Executor
}

func newGMEnv(t *testing.T, test bool) *gmEnv {
	t.Helper()
	v := newEnv(t)
	v.exec(t, `UPDATE accounts SET is_test = $2 WHERE account_id = $1`, acct, test)
	reg := tx.NewRegistry()
	if err := quest.RegisterGM(reg, quest.GMDeps{Deps: quest.Deps{Rules: v.rules, Rewards: snapshots{}},
		Tests: accountdb.New(v.f.Pool)}); err != nil {
		t.Fatal(err)
	}
	e, err := tx.NewExecutor(tx.Deps{Store: requestdb.New(v.f.Pool), Registry: reg, Clock: clock.NewFake(t0),
		IDs: id.NewSequence(90_000), ConfigHash: func() string { return cfg }, Events: v.events, Log: slog.New(slog.DiscardHandler),
		Config: tx.Config{CommitTimeout: 10e9, ResultRetention: 24 * 3600e9}})
	if err != nil {
		t.Fatal(err)
	}
	return &gmEnv{env: v, gm: e}
}

func (v *gmEnv) set(t *testing.T, req, questID, state string) tx.Reply {
	t.Helper()
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_GM_SET_QUEST_STATE,
		req, &pb.GmQuestStateSet{QuestId: questID, State: state, Operator: "planner-a"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return v.gm.Execute(context.Background(), cmd)
}

func wantGM(t *testing.T, rep tx.Reply, code pb.ErrorCode) {
	t.Helper()
	ok := rep.Result.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS
	if (code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED) != ok || rep.Result.GetErrorCode() != code {
		t.Fatalf("result %s %s, want %s", rep.Result.GetResult(), rep.Result.GetErrorCode(), code)
	}
}

func (v *gmEnv) state(t *testing.T, questID string) string {
	t.Helper()
	return v.str(t, `SELECT COALESCE(max(state), '-') FROM quest_instances WHERE character_id = $1 AND quest_id = $2
		AND accepted_at = (SELECT max(accepted_at) FROM quest_instances WHERE character_id = $1 AND quest_id = $2)`, char, questID)
}

// AVAILABLE → ACTIVE accepts (frozen objectives from zero); ACTIVE →
// COMPLETABLE fills the open objectives, one progress row each under the
// root event gm:<request_id>; COMPLETABLE → ABANDONED closes it. A resend
// replays without moving anything.
func TestD09GMQuestStateAlongEdges(t *testing.T) {
	v := newGMEnv(t, true)
	wantGM(t, v.set(t, "j1", "q_kill", "ACTIVE"), pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if s := v.state(t, "q_kill"); s != "ACTIVE" {
		t.Fatalf("state %s", s)
	}
	if p := v.progress(t, char, "q_kill", "o_kill"); p != 0 {
		t.Errorf("fresh progress %d", p)
	}
	wantGM(t, v.set(t, "j2", "q_kill", "COMPLETABLE"), pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if s := v.state(t, "q_kill"); s != "COMPLETABLE" {
		t.Fatalf("state %s", s)
	}
	if p := v.progress(t, char, "q_kill", "o_kill"); p != 3 {
		t.Errorf("o_kill progress %d, want 3", p)
	}
	if n := v.int(t, `SELECT count(*) FROM quest_progress_events WHERE root_event_id = 'gm:j2' AND request_id = 'j2'`); n != 2 {
		t.Errorf("%d progress rows under gm:j2, want 2", n)
	}
	if again := v.set(t, "j2", "q_kill", "COMPLETABLE"); !again.Replayed {
		t.Error("resend not replayed")
	}
	wantGM(t, v.set(t, "j3", "q_kill", "ABANDONED"), pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if s := v.state(t, "q_kill"); s != "ABANDONED" {
		t.Errorf("state %s", s)
	}
	// 总指挥 2026-12-30 (P2-B17): the quest.* events of a GM jump carry the
	// account's test mark, like every other test-account event.
	if len(v.events.evs) == 0 {
		t.Fatal("no quest events from the GM jumps")
	}
	for _, ev := range v.events.evs {
		if !ev.TestMarked {
			t.Errorf("event %s of a GM quest jump not test-marked", ev.Name)
		}
	}
}

// Only edges: a target that is not an edge from the current state is
// QUEST_NOT_AVAILABLE; an edge this interface does not drive (rewards,
// failure) is GM_VALUE_OUT_OF_RANGE; a main quest is not abandoned; an
// open choice objective is not filled; an unknown quest or state is
// refused. Nothing moves.
func TestD09GMQuestStateRefusals(t *testing.T) {
	v := newGMEnv(t, true)
	wantGM(t, v.set(t, "r1", "q_kill", "COMPLETED"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
	wantGM(t, v.set(t, "r2", "q_kill", "COMPLETABLE"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
	wantGM(t, v.set(t, "r3", "nope", "ACTIVE"), pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN)
	wantGM(t, v.set(t, "r4", "q_kill", "DONE"), pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	if n := v.int(t, `SELECT count(*) FROM quest_instances`); n != 0 {
		t.Fatalf("%d instances after refusals", n)
	}
	wantGM(t, v.set(t, "r5", "q_kill", "ACTIVE"), pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantGM(t, v.set(t, "r6", "q_kill", "FAILED"), pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE)
	wantGM(t, v.set(t, "r7", "q_kill", "COMPLETABLE"), pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantGM(t, v.set(t, "r8", "q_kill", "REWARDING"), pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE)
	if s := v.state(t, "q_kill"); s != "COMPLETABLE" {
		t.Errorf("state %s after refused edges", s)
	}
	wantGM(t, v.set(t, "m1", "q_main", "ACTIVE"), pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantGM(t, v.set(t, "m2", "q_main", "ABANDONED"), pb.ErrorCode_ERROR_CODE_QUEST_ABANDON_NOT_ALLOWED)
	wantGM(t, v.set(t, "m3", "q_main", "COMPLETABLE"), pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE)
	if s := v.state(t, "q_main"); s != "ACTIVE" {
		t.Errorf("main quest state %s", s)
	}
	if p := v.progress(t, char, "q_main", "o_interact"); p != 0 {
		t.Errorf("main quest filled %d despite the open choice", p)
	}
}

// Red line ① (总指挥 2026-12-30): a formal account's character is refused
// with GM_NOT_TEST_ACCOUNT and no quest table changes.
func TestD09GMQuestStateFormalAccountRefused(t *testing.T) {
	v := newGMEnv(t, false)
	wantGM(t, v.set(t, "f1", "q_kill", "ACTIVE"), pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT)
	for _, tb := range []string{"quest_instances", "quest_objective_progress", "quest_progress_events"} {
		if n := v.int(t, `SELECT count(*) FROM `+tb); n != 0 {
			t.Errorf("%s: %d rows", tb, n)
		}
	}
}
