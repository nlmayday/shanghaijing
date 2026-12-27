package quest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Events of the domain (06_data/03 §7; telemetry/events.yaml).
const (
	EventAccepted   = "quest.instance.accepted"
	EventProgressed = "quest.objective.progressed"
	EventCompleted  = "quest.instance.completed"
	EventAbandoned  = "quest.instance.abandoned"
)

// abandonPlayer is the abandon reason of the player's command.
const abandonPlayer = "PLAYER"

// RewardSnapshots freezes a reward bundle at accept: the generation inputs
// of the bundle's grants as a JSON object ("{}" for no bundle; P2-B14,
// 总指挥 2026-12-15 option b). An unknown bundle is an error.
type RewardSnapshots interface {
	RewardSnapshot(bundleID string) ([]byte, error)
}

// Deps are the command handlers' collaborators.
type Deps struct {
	Rules   Rules
	Rewards RewardSnapshots
}

// Register adds QUEST_ACCEPT, QUEST_ABANDON, DIALOGUE_CHOOSE and
// QUEST_PIN_SET to reg.
// Each runs in the executor's transaction under the character lock, so
// two commands of one character never interleave (concurrent accepts of
// one quest: one succeeds, the other is QUEST_NOT_AVAILABLE; the live
// index of quest_instances holds even without the lock).
func Register(reg *tx.Registry, d Deps) error {
	if d.Rules.quests == nil {
		return errors.New("quest: Register needs bound rules")
	}
	if d.Rewards == nil {
		return errors.New("quest: Register needs the reward snapshots")
	}
	h := handlers{d: d}
	lock := func(c tx.Command) ([]tx.LockKey, error) {
		return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
	}
	for _, x := range []tx.Handler{
		{Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, Run: h.accept,
			Events: []string{EventAccepted, EventProgressed, EventCompleted},
			Codes: []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE,
				pb.ErrorCode_ERROR_CODE_QUEST_SLOT_FULL, pb.ErrorCode_ERROR_CODE_QUEST_NODE_INSUFFICIENT}},
		{Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_ABANDON, Run: h.abandon,
			Events: []string{EventAbandoned},
			Codes: []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_QUEST_NOT_ACTIVE,
				pb.ErrorCode_ERROR_CODE_QUEST_ABANDON_NOT_ALLOWED}},
		{Operation: pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE, Run: h.choose,
			Events: []string{EventProgressed, EventCompleted},
			Codes:  []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID}},
		// P2-B13c: the pin order moves no asset and has no event in the catalogue.
		{Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_PIN_SET, Run: h.pinSet, NoEvents: true,
			Codes: []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_QUEST_PIN_INVALID}},
	} {
		x.Scope, x.Locks = tx.ScopeCharacter, lock
		if err := reg.Register(x); err != nil {
			return err
		}
	}
	return nil
}

type handlers struct{ d Deps }

// accept is QUEST_ACCEPT (AVAILABLE → ACTIVE): a new instance with the
// versions, objectives, targets and filters of the configuration in force,
// progress from zero; landmarks the character has already discovered
// count at once (14 §5: exploration reads the permanent discoveries). The
// server-built variant (payload, no client body) is an accept trigger's
// (P2-B20, autoAccept).
func (h handlers) accept(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	if p, ok := w.Cmd.Payload.(*pb.QuestAccept); ok && w.Cmd.Body == nil && p.GetQuestId() != "" {
		return h.autoAccept(ctx, w, p.GetQuestId())
	}
	b := w.Cmd.Body.GetQuestAccept()
	if b == nil || b.GetQuestId() == "" {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	q, ok := h.d.Rules.Quest(b.GetQuestId())
	if !ok || (q.AcceptNPC != "" && w.Cmd.NPC != q.AcceptNPC) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE), nil
	}
	return h.admit(ctx, w, q, Available, false)
}

// admit accepts q when its derived state is from (AVAILABLE for a player,
// TRIGGERABLE for a trigger: TRIGGERABLE → AVAILABLE → ACTIVE in this one
// transaction), the realm node suffices and the type's cap has room. A
// trigger's refusals are FAILED_RETRYABLE (auto): nothing is stored.
func (h handlers) admit(ctx context.Context, w *tx.Work, q Quest, from State, auto bool) (tx.Outcome, error) {
	refuse := tx.Reject
	if auto {
		refuse = tx.Retry
	}
	st, err := h.d.Rules.stateOf(ctx, w.Tx, w.Cmd.Actor, q)
	if err != nil {
		return tx.Outcome{}, err
	}
	if st != from {
		return refuse(pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE), nil
	}
	if below, err := belowNode(ctx, w, q); err != nil {
		return tx.Outcome{}, err
	} else if below {
		return refuse(pb.ErrorCode_ERROR_CODE_QUEST_NODE_INSUFFICIENT), nil
	}
	if limit, full, err := h.atCap(ctx, w, q); err != nil {
		return tx.Outcome{}, err
	} else if full {
		out := refuse(pb.ErrorCode_ERROR_CODE_QUEST_SLOT_FULL)
		if !auto {
			out.QuestSlotFull = &pb.QuestSlotFull{Kind: kindProto(q.Type), Cap: uint32(limit)}
		}
		return out, nil
	}
	return h.open(ctx, w, q, refuse)
}

// open writes the instance, counts the discovered landmarks and emits.
func (h handlers) open(ctx context.Context, w *tx.Work, q Quest, refuse func(pb.ErrorCode) tx.Outcome) (tx.Outcome,
	error) {
	in, err := h.insert(ctx, w, q)
	if errors.Is(err, questdb.ErrLive) {
		return refuse(pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE), nil
	}
	if err != nil {
		return tx.Outcome{}, err
	}
	w.Emit(acceptedEvent(w, in))
	a, err := h.prefill(ctx, w, q)
	if err != nil {
		return tx.Outcome{}, err
	}
	for _, ev := range a.Events {
		w.Emit(ev)
	}
	return tx.Success(nil), nil
}

// belowNode reports whether the character's realm node is below the
// quest's required node (P2-S07e, ISS-333⑥; a character without a
// progress row is at node 1).
func belowNode(ctx context.Context, w *tx.Work, q Quest) (bool, error) {
	if q.RequiredNode <= 1 {
		return false, nil
	}
	row, _, err := progressdb.Read(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return false, err
	}
	return row.Node < q.RequiredNode, nil
}

// atCap reports whether the character already has as many quests of the
// type in progress as 14 §3 allows (a COMPLETABLE one holds its place
// until it is submitted), with the type's cap.
func (h handlers) atCap(ctx context.Context, w *tx.Work, q Quest) (int, bool, error) {
	limit, ok := h.d.Rules.AcceptCap(q.Type)
	if !ok {
		return 0, false, nil
	}
	live, err := questdb.Live(ctx, w.Tx, w.Cmd.Actor, true)
	if err != nil {
		return 0, false, err
	}
	n := 0
	for _, in := range live {
		if in.QuestType == q.Type {
			n++
		}
	}
	return limit, n >= limit, nil
}

// insert writes the instance and its frozen objectives.
func (h handlers) insert(ctx context.Context, w *tx.Work, q Quest) (questdb.Instance, error) {
	attempt, err := questdb.NextAttempt(ctx, w.Tx, w.Cmd.Actor, q.ID)
	if err != nil {
		return questdb.Instance{}, err
	}
	snapshot, err := h.d.Rewards.RewardSnapshot(q.RewardBundleID)
	if err != nil {
		return questdb.Instance{}, fmt.Errorf("%w: quest %s: %w", tx.ErrInvariant, q.ID, err)
	}
	in := questdb.Instance{ID: int64(w.IDs.Next()), Character: w.Cmd.Actor, QuestID: q.ID, QuestType: q.Type,
		TitleKey: q.TitleKey, State: string(Active), QuestVersion: q.QuestVersion, ObjectiveVersion: q.ObjectiveVersion,
		RewardVersion: q.RewardVersion, RewardBundleID: q.RewardBundleID, RewardSnapshot: snapshot, Attempt: attempt,
		AcceptRequestID: w.Cmd.RequestID, AcceptedAt: w.Now}
	if err := questdb.InsertInstance(ctx, w.Tx, in, w.Now); err != nil {
		return questdb.Instance{}, err
	}
	for _, o := range q.Objectives {
		spec, err := json.Marshal(o.Spec)
		if err != nil {
			return questdb.Instance{}, fmt.Errorf("quest: spec of %s: %w", o.ID, err)
		}
		if err := questdb.InsertObjective(ctx, w.Tx, questdb.Objective{InstanceID: in.ID, ID: o.ID,
			EventType: o.EventType, Spec: spec, Order: o.Order, DescKey: o.DescKey, Target: o.Count}, w.Now); err != nil {
			return questdb.Instance{}, err
		}
	}
	return in, nil
}

// prefill counts the landmarks already discovered, each under the root
// event of its discovery.
func (h handlers) prefill(ctx context.Context, w *tx.Work, q Quest) (Applied, error) {
	var lms []string
	for _, o := range q.Objectives {
		if o.EventType == TypeVisit && o.Spec.LandmarkID != "" {
			lms = append(lms, o.Spec.LandmarkID)
		}
	}
	found, err := questdb.Discovered(ctx, w.Tx, w.Cmd.Actor, lms)
	if err != nil {
		return Applied{}, err
	}
	var out Applied
	for _, lm := range lms {
		root, ok := found[lm]
		if !ok {
			continue
		}
		a, err := Apply(ctx, w.Tx, Event{Character: w.Cmd.Actor, Kind: KindVisitLandmark, Ref: lm, RootEventID: root,
			RequestID: w.Cmd.RequestID, At: w.Now})
		if err != nil {
			return Applied{}, err
		}
		out.add(a)
	}
	return out, nil
}

// abandon is QUEST_ABANDON (ACTIVE/COMPLETABLE → ABANDONED; the quest is
// AVAILABLE again and a new acceptance starts from zero). Main quests
// cannot be abandoned (14 §3).
func (h handlers) abandon(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetQuestAbandon()
	if b == nil || b.GetQuestId() == "" {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	live, err := questdb.Live(ctx, w.Tx, w.Cmd.Actor, true)
	if err != nil {
		return tx.Outcome{}, err
	}
	var in *questdb.Instance
	for i := range live {
		if live[i].QuestID == b.GetQuestId() {
			in = &live[i]
		}
	}
	switch {
	case in == nil:
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_NOT_ACTIVE), nil
	case in.QuestType == QuestTypeMain:
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_ABANDON_NOT_ALLOWED), nil
	case !CanMove(State(in.State), Abandoned):
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_NOT_ACTIVE), nil
	}
	objs, err := questdb.Objectives(ctx, w.Tx, []int64{in.ID}, true)
	if err != nil {
		return tx.Outcome{}, err
	}
	if _, err := questdb.SetState(ctx, w.Tx, in.ID, in.State, string(Abandoned), w.Now); err != nil {
		return tx.Outcome{}, err
	}
	w.Emit(abandonedEvent(w, *in, objs[in.ID]))
	return tx.Success(nil), nil
}

// choose is DIALOGUE_CHOOSE: the option, made on a screen of a CHOICE
// objective's dialogue, completes that objective; the client never moves
// a quest itself. Nothing to move is QUEST_DIALOGUE_INVALID.
func (h handlers) choose(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetDialogueChoose()
	if b == nil || b.GetDialogueId() == "" || b.GetOptionId() == "" {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	if !h.d.Rules.HasChoice(b.GetDialogueId(), b.GetOptionId()) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID), nil
	}
	a, err := Apply(ctx, w.Tx, Event{Character: w.Cmd.Actor, Kind: KindChoice, Ref: b.GetOptionId(),
		Dialogue: b.GetDialogueId(), RootEventID: w.RootEventID, RequestID: w.Cmd.RequestID, At: w.Now})
	if err != nil {
		return tx.Outcome{}, err
	}
	if !a.Changed {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID), nil
	}
	for _, ev := range a.Events {
		w.Emit(ev)
	}
	return tx.Success(nil), nil
}

// stateOf derives one quest's state for the character.
func (r Rules) stateOf(ctx context.Context, q questdb.Querier, character int64, qu Quest) (State, error) {
	all, err := r.States(ctx, q, character)
	if err != nil {
		return "", err
	}
	return all[qu.ID], nil
}

func acceptedEvent(w *tx.Work, in questdb.Instance) telemetry.Event {
	f := []telemetry.Field{telemetry.Int("quest_instance_id", in.ID), telemetry.String("quest_id", in.QuestID),
		telemetry.String("quest_version", in.QuestVersion), telemetry.String("objective_version", in.ObjectiveVersion),
		telemetry.String("reward_version", in.RewardVersion), telemetry.Int("attempt", int64(in.Attempt)),
		telemetry.Bool("shared", false)}
	if w.Cmd.NPC != "" {
		f = append(f, telemetry.String("source_npc", w.Cmd.NPC))
	}
	return telemetry.Event{Name: EventAccepted, Class: telemetry.ClassBusiness, OccurredUnixMs: w.Now.UnixMilli(),
		Character: w.Cmd.Actor, Account: w.Cmd.Account, Fields: f}
}

func abandonedEvent(w *tx.Work, in questdb.Instance, objs []questdb.Objective) telemetry.Event {
	state := ""
	for i, o := range objs {
		if i > 0 {
			state += ","
		}
		state += o.ID + ":" + strconv.FormatInt(o.Progress, 10) + "/" + strconv.FormatInt(o.Target, 10)
	}
	return telemetry.Event{Name: EventAbandoned, Class: telemetry.ClassBusiness, OccurredUnixMs: w.Now.UnixMilli(),
		Character: w.Cmd.Actor, Account: w.Cmd.Account, Fields: []telemetry.Field{
			telemetry.Int("quest_instance_id", in.ID), telemetry.String("quest_id", in.QuestID),
			telemetry.String("objective_state", state), telemetry.String("reason", abandonPlayer)}}
}
