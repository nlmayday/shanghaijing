package reward

import (
	"context"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/rewarddb"
)

// Settlement is the settlement event of a quest instance's reward: the
// root event of everything it grants, the same on every retry
// (05_technology/02 §10).
func Settlement(instanceID int64) string {
	return "reward:quest:" + strconv.FormatInt(instanceID, 10)
}

// submitBody is the quest ID of a client QUEST_SUBMIT or of the
// Deliverer's server-built one.
func submitBody(c tx.Command) (string, bool) {
	if b := c.Body.GetQuestSubmit(); b != nil {
		return b.GetQuestId(), b.GetQuestId() != ""
	}
	if p, ok := c.Payload.(*pb.QuestSubmit); ok && p != nil {
		return p.GetQuestId(), p.GetQuestId() != ""
	}
	return "", false
}

// submit is QUEST_SUBMIT: COMPLETABLE → REWARDING → COMPLETED in one
// transaction (an instance found in REWARDING resumes under the same
// settlement event). The submit NPC, when the quest names one, must be
// the one the command names.
func (h handler) submit(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	questID, ok := submitBody(w.Cmd)
	if !ok {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	npc, known := h.d.Quests.SubmitNPC(questID)
	if !known || (npc != "" && w.Cmd.NPC != npc) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_NOT_COMPLETABLE), nil
	}
	in, found, err := rewardable(ctx, w, questID)
	if err != nil || !found {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_NOT_COMPLETABLE), err
	}
	if in.State == stateCompletable {
		if _, err := questdb.SetState(ctx, w.Tx, in.ID, stateCompletable, stateRewarding, w.Now); err != nil {
			return tx.Outcome{}, err
		}
	}
	rules := h.d.Rules()
	b, err := bundleOf(w, rules, in)
	if err != nil {
		return tx.Outcome{}, err
	}
	s, err := newSettle(ctx, h, w, rules, questOrigin(in), Settlement(in.ID), b)
	if err != nil {
		return tx.Outcome{}, err
	}
	out, err := s.run(ctx)
	if err != nil || out.Status != tx.StatusSuccess {
		return out, err
	}
	if _, err := questdb.SetState(ctx, w.Tx, in.ID, stateRewarding, stateCompleted, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	return out, nil
}

// rewardable is the character's live instance of the quest in COMPLETABLE
// or REWARDING, locked.
func rewardable(ctx context.Context, w *tx.Work, questID string) (questdb.Instance, bool, error) {
	live, err := questdb.Live(ctx, w.Tx, w.Cmd.Actor, true)
	if err != nil {
		return questdb.Instance{}, false, err
	}
	for _, in := range live {
		if in.QuestID == questID && (in.State == stateCompletable || in.State == stateRewarding) {
			return in, true, nil
		}
	}
	return questdb.Instance{}, false, nil
}

// entitlement creates (or finds) and returns the instance's reward
// entitlement, locked; an already consumed one is an invariant breach (the
// instance would be COMPLETED).
func (s *settle) entitlement(ctx context.Context) error {
	e, err := rewarddb.EnsureEntitlement(ctx, s.w.Tx, rewarddb.Entitlement{ID: int64(s.w.IDs.Next()),
		Character: s.w.Cmd.Actor, SourceType: s.in.sourceType, SourceID: s.in.sourceID,
		RewardKey: s.bundleKey(), State: rewarddb.StateCreated, Payload: s.payload(), Settlement: s.root,
		Chapter: s.b.Chapter}, s.w.Now)
	if err != nil {
		return err
	}
	if e.State != rewarddb.StateCreated {
		return fmt.Errorf("%w: entitlement %d of %s %s is %s", tx.ErrInvariant, e.ID, s.in.sourceType, s.in.sourceID, e.State)
	}
	s.ent = e
	return nil
}

// awaiting records the rewards of later systems as AWAITING_SYSTEM
// entitlements (one per kind and reference).
func (s *settle) awaiting(ctx context.Context) error {
	for _, a := range s.b.Awaiting {
		payload := fmt.Appendf(nil, `{"kind":%q,"ref":%q,"bundle":%q}`, a.Kind, a.Ref, s.b.ID)
		_, err := rewarddb.EnsureEntitlement(ctx, s.w.Tx, rewarddb.Entitlement{ID: int64(s.w.IDs.Next()),
			Character: s.w.Cmd.Actor, SourceType: s.in.sourceType, SourceID: s.in.sourceID,
			RewardKey: s.bundleKey() + "/" + a.Kind + ":" + a.Ref, State: rewarddb.StateAwaitingSystem,
			Payload: payload, Settlement: s.root}, s.w.Now)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *settle) bundleKey() string {
	if s.b.ID == "" {
		return "none"
	}
	return s.b.ID
}

func (s *settle) payload() []byte {
	return fmt.Appendf(nil, `{"bundle":%q,"reward_version":%q,"quest_id":%q}`, s.b.ID, s.in.rewardVersion, s.in.questID)
}
