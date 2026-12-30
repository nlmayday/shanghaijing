package quest

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
)

// The GM quest state set (GM_SET_QUEST_STATE, P2-D09): a test account's
// quest moves one edge of the state machine (05_technology/02 §10) per
// command, so a scripted test can stand a quest where it needs it. It is a
// server-only asset command (payload GmQuestStateSet, built by the GM debug
// interface), idempotent by (character, request_id), assembled only in dev
// and test. The edges it drives:
//
//   - AVAILABLE → ACTIVE: the accept itself (node gate and type cap apply);
//   - ACTIVE → COMPLETABLE: the open objectives are filled, one
//     quest_progress_events row each under the root event gm:<request_id>
//     (the audit of the jump); an open CHOICE objective is refused (its
//     option is the player's);
//   - ACTIVE, COMPLETABLE → ABANDONED: as QUEST_ABANDON (not a main quest).
//
// Other edges of the machine (rewards, failure, migration) settle assets or
// belong to other systems and are refused (GM_VALUE_OUT_OF_RANGE); a target
// that is not an edge from the current state is QUEST_NOT_AVAILABLE.

// TestAccounts reads an account's is_test mark (persist/accountdb).
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// GMDeps are the GM command's collaborators.
type GMDeps struct {
	Deps
	Tests TestAccounts
}

// gmRootPrefix starts the root event of a GM jump's progress rows.
const gmRootPrefix = "gm:"

var gmCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN,
	pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
	pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE, pb.ErrorCode_ERROR_CODE_QUEST_SLOT_FULL,
	pb.ErrorCode_ERROR_CODE_QUEST_NODE_INSUFFICIENT, pb.ErrorCode_ERROR_CODE_QUEST_ABANDON_NOT_ALLOWED}

// RegisterGM adds GM_SET_QUEST_STATE to reg (dev and test assemblies).
func RegisterGM(reg *tx.Registry, d GMDeps) error {
	if d.Rules.quests == nil || d.Rewards == nil || d.Tests == nil {
		return errors.New("quest: RegisterGM needs bound rules, reward snapshots and test accounts")
	}
	h := gmHandler{handlers{d: d.Deps}, d.Tests}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_GM_SET_QUEST_STATE,
		Scope: tx.ScopeCharacter, ServerOnly: true, Codes: gmCodes, Run: h.run,
		Events: []string{EventAccepted, EventProgressed, EventCompleted, EventAbandoned},
		Locks: func(c tx.Command) ([]tx.LockKey, error) {
			return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
		}})
}

type gmHandler struct {
	handlers
	tests TestAccounts
}

func (h gmHandler) run(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	p, ok := w.Cmd.Payload.(*pb.GmQuestStateSet)
	if !ok || p.GetOperator() == "" || p.GetQuestId() == "" {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	test, err := h.tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("quest: test mark of account %d: %w", w.Cmd.Account, err)
	}
	if !test {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT), nil
	}
	w.MarkTest() // the quest.* events of the jump carry the account's test mark (P2-B17)
	q, ok := h.d.Rules.Quest(p.GetQuestId())
	if !ok {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN), nil
	}
	to := State(p.GetState())
	if !slices.Contains(States(), to) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	from, err := h.d.Rules.stateOf(ctx, w.Tx, w.Cmd.Actor, q)
	if err != nil {
		return tx.Outcome{}, err
	}
	if !CanMove(from, to) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE), nil
	}
	return h.move(ctx, w, q, from, to)
}

// move drives one supported edge.
func (h gmHandler) move(ctx context.Context, w *tx.Work, q Quest, from, to State) (tx.Outcome, error) {
	switch {
	case from == Available && to == Active:
		return h.admit(ctx, w, q, Available, false)
	case from == Active && to == Completable:
		return h.fill(ctx, w, q)
	case to == Abandoned:
		return h.close(ctx, w, q)
	}
	return tx.Reject(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE), nil
}

// live is the character's in-progress instance of q (locked).
func live(ctx context.Context, w *tx.Work, q Quest) (questdb.Instance, bool, error) {
	all, err := questdb.Live(ctx, w.Tx, w.Cmd.Actor, true)
	if err != nil {
		return questdb.Instance{}, false, err
	}
	i := slices.IndexFunc(all, func(in questdb.Instance) bool { return in.QuestID == q.ID })
	if i < 0 {
		return questdb.Instance{}, false, nil
	}
	return all[i], true, nil
}

// fill completes the open objectives of the live instance and moves it to
// COMPLETABLE; an open CHOICE objective refuses the jump.
func (h gmHandler) fill(ctx context.Context, w *tx.Work, q Quest) (tx.Outcome, error) {
	in, ok, err := live(ctx, w, q)
	if err != nil || !ok {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE), err
	}
	all, err := questdb.Objectives(ctx, w.Tx, []int64{in.ID}, true)
	if err != nil {
		return tx.Outcome{}, err
	}
	objs := all[in.ID]
	if slices.ContainsFunc(objs, func(o questdb.Objective) bool { return o.EventType == TypeChoice && !o.Done() }) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE), nil
	}
	root := gmRootPrefix + w.Cmd.RequestID
	for i, o := range objs {
		if o.Done() {
			continue
		}
		c := questdb.Count{RootEventID: root, InstanceID: in.ID, ObjectiveID: o.ID, Delta: o.Target - o.Progress,
			Before: o.Progress, RequestID: w.Cmd.RequestID}
		if _, err := questdb.Record(ctx, w.Tx, c, w.Now); err != nil {
			return tx.Outcome{}, err
		}
		objs[i].Progress = o.Target
	}
	if _, err := questdb.SetState(ctx, w.Tx, in.ID, string(Active), string(Completable), w.Now); err != nil {
		return tx.Outcome{}, err
	}
	w.Emit(completedEvent(w.Now, w.Cmd.RequestID, root, in, objs))
	return tx.Success(nil), nil
}

// close abandons the live instance as QUEST_ABANDON does.
func (h gmHandler) close(ctx context.Context, w *tx.Work, q Quest) (tx.Outcome, error) {
	in, ok, err := live(ctx, w, q)
	switch {
	case err != nil:
		return tx.Outcome{}, err
	case !ok:
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE), nil
	case in.QuestType == QuestTypeMain:
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_ABANDON_NOT_ALLOWED), nil
	}
	objs, err := questdb.Objectives(ctx, w.Tx, []int64{in.ID}, true)
	if err != nil {
		return tx.Outcome{}, err
	}
	if _, err := questdb.SetState(ctx, w.Tx, in.ID, in.State, string(Abandoned), w.Now); err != nil {
		return tx.Outcome{}, err
	}
	w.Emit(abandonedEvent(w, in, objs[in.ID]))
	return tx.Success(nil), nil
}
