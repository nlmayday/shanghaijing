package quest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
)

// Landmark prerequisites and accept triggers (P2-B20; 03_content/08 §2
// SQ104 “发现狐火林”, SQ107 “断尾石自动触发”; 14 §4, §5 探索行).
//
//   - quests.prerequisite_landmark_ids: the quest stays HIDDEN until the
//     character has discovered every one (landmark_discoveries, the
//     permanent record); the NPC menu does not list it and QUEST_ACCEPT is
//     QUEST_NOT_AVAILABLE.
//   - quests.accept_trigger_landmark_id / accept_trigger_region_id: once
//     its prerequisites are met the quest is TRIGGERABLE. Entering the
//     landmark (its discovery committed) or the region accepts it: the
//     book submits QUEST_ACCEPT built by the server (payload, no client
//     body) under a request ID derived from the character, the quest and
//     the attempt, so a repeated or concurrent trigger accepts once. A
//     trigger that cannot accept now (prerequisites, cap, node) stores
//     nothing (FAILED_RETRYABLE): the next entry tries again. A player's
//     own QUEST_ACCEPT of a triggered quest is QUEST_NOT_AVAILABLE.

// Executor runs a server-built asset command (*tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
}

// AutoAcceptRequestID is the request ID of a trigger's acceptance of
// questID for character, attempt being the attempt it creates.
func AutoAcceptRequestID(character int64, questID string, attempt int) string {
	return fmt.Sprintf("quest-auto:%d:%s:%d", character, questID, attempt)
}

// bindTrigger reads the landmark prerequisites and the accept trigger of
// a quest row into q.
func bindTrigger(q *Quest, row map[string]any) error {
	q.PrereqLandmarks = strs(row["prerequisite_landmark_ids"])
	if len(q.PrereqLandmarks) == 0 {
		q.PrereqLandmarks = nil
	}
	q.TriggerLandmark, q.TriggerRegion = str(row["accept_trigger_landmark_id"]), str(row["accept_trigger_region_id"])
	switch {
	case q.TriggerLandmark != "" && q.TriggerRegion != "":
		return fmt.Errorf("quest: %s names both a landmark and a region accept trigger", q.ID)
	case q.triggered() && q.AcceptNPC != "":
		return fmt.Errorf("quest: %s has an accept trigger and accept NPC %s: a triggered quest is accepted only by its trigger",
			q.ID, q.AcceptNPC)
	}
	return nil
}

func (q Quest) triggered() bool { return q.TriggerLandmark != "" || q.TriggerRegion != "" }

// TriggeredBy lists the quests (configuration order) that entering ref
// accepts: a landmark for KindVisitLandmark, a region for KindVisitRegion.
func (r Rules) TriggeredBy(kind Kind, ref string) []string {
	var out []string
	for _, id := range r.order {
		q := r.quests[id]
		if (kind == KindVisitLandmark && q.TriggerLandmark == ref) || (kind == KindVisitRegion && q.TriggerRegion == ref) {
			if ref != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

// triggers are the entries that accept a TRIGGERABLE quest of st
// (configuration order, each once): the log's Triggers (ISS-362).
func (r Rules) triggers(st map[string]State) []Watch {
	var out []Watch
	for _, id := range r.order {
		q := r.quests[id]
		if st[id] != Triggerable {
			continue
		}
		w := Watch{Kind: KindVisitLandmark, Ref: q.TriggerLandmark}
		if q.TriggerRegion != "" {
			w = Watch{Kind: KindVisitRegion, Ref: q.TriggerRegion}
		}
		if w.Ref != "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// derive is one quest's state before acceptance: HIDDEN until every
// prerequisite quest is completed and every prerequisite landmark is
// discovered, then TRIGGERABLE for a triggered quest, AVAILABLE otherwise.
func (q Quest) derive(done map[string]bool, found map[string]string) State {
	for _, p := range q.Prereqs {
		if !done[p] {
			return Hidden
		}
	}
	for _, lm := range q.PrereqLandmarks {
		if _, ok := found[lm]; !ok {
			return Hidden
		}
	}
	if q.triggered() {
		return Triggerable
	}
	return Available
}

// autoAccept is the trigger's QUEST_ACCEPT (payload built by the server):
// a landmark trigger needs the committed discovery; any refusal is
// FAILED_RETRYABLE, so nothing is stored and the next entry runs again.
func (h handlers) autoAccept(ctx context.Context, w *tx.Work, id string) (tx.Outcome, error) {
	q, ok := h.d.Rules.Quest(id)
	if !ok || !q.triggered() {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	if q.TriggerLandmark != "" {
		found, err := questdb.Discovered(ctx, w.Tx, w.Cmd.Actor, []string{q.TriggerLandmark})
		if err != nil {
			return tx.Outcome{}, err
		}
		if _, ok := found[q.TriggerLandmark]; !ok {
			return tx.Retry(pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE), nil
		}
	}
	return h.admit(ctx, w, q, Triggerable, true)
}

// trigger accepts the quests ev's entry triggers (P2-B20). A failure is
// logged and forgotten: the next entry tries again.
func (b *Book) trigger(ctx context.Context, ev Event) bool {
	if b.d.Exec == nil || (ev.Kind != KindVisitLandmark && ev.Kind != KindVisitRegion) {
		return false
	}
	ids := b.d.Rules.TriggeredBy(ev.Kind, ev.Ref)
	if len(ids) == 0 {
		return false
	}
	account, due, err := b.due(ctx, ev.Character, ids)
	if err != nil {
		b.d.Log.Warn("quest: trigger not read", slog.Int64("character_id", ev.Character),
			slog.String("ref", ev.Ref), slog.String("error", err.Error()))
		return false
	}
	accepted := false
	for _, d := range due {
		id, attempt := d.id, d.attempt
		cmd, err := tx.NewServerCommand(tx.ScopeCharacter, ev.Character, account,
			pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, AutoAcceptRequestID(ev.Character, id, attempt),
			&pb.QuestAccept{QuestId: id}, b.d.Clock.Now())
		if err != nil {
			return accepted
		}
		res := b.d.Exec.Execute(ctx, cmd).Result
		switch res.GetResult() {
		case pb.AssetResult_ASSET_RESULT_SUCCESS:
			accepted = true
		case pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE:
			b.d.Log.Info("quest: trigger waits for the next entry", slog.Int64("character_id", ev.Character),
				slog.String("quest_id", id), slog.String("code", res.GetErrorCode().String()))
		default:
			b.d.Log.Warn("quest: trigger not accepted", slog.Int64("character_id", ev.Character),
				slog.String("quest_id", id), slog.String("result", res.GetResult().String()),
				slog.String("code", res.GetErrorCode().String()))
		}
	}
	return accepted
}

// dueQuest is a TRIGGERABLE quest and the attempt its acceptance creates.
type dueQuest struct {
	id      string
	attempt int
}

// due reads, in one read-only snapshot, the character's account and the
// TRIGGERABLE quests among ids (in their order).
func (b *Book) due(ctx context.Context, character int64, ids []string) (int64, []dueQuest, error) {
	var account int64
	var due []dueQuest
	err := pgx.BeginTxFunc(ctx, b.d.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(q pgx.Tx) error {
			st, err := b.d.Rules.States(ctx, q, character)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if st[id] != Triggerable {
					continue
				}
				n, err := questdb.NextAttempt(ctx, q, character, id)
				if err != nil {
					return err
				}
				due = append(due, dueQuest{id: id, attempt: n})
			}
			if len(due) == 0 {
				return nil
			}
			account, _, err = questdb.Owner(ctx, q, character)
			return err
		})
	if err != nil {
		return 0, nil, fmt.Errorf("quest: triggers of %d: %w", character, err)
	}
	if len(due) > 0 && account <= 0 {
		return 0, nil, errors.New("quest: trigger: character without an account")
	}
	return account, due, nil
}
