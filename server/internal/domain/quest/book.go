package quest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Watch is one (event kind, reference) an unfinished objective of an
// ACTIVE instance waits for: the world asks for a new log only after an
// event one of a character's watches names.
type Watch struct {
	Kind     Kind
	Ref      string
	Progress int64 // the objective's committed count (an escort resumes from it)
}

// Log is a character's quest log as the world shows it: the in-progress
// instances (SelfState.quests, QuestTrackerUpdate) and what they wait for.
// Version is the sum of the character's instance versions: any committed
// change raises it, so the world applies only a newer log.
type Log struct {
	Version int64
	Tracks  []*pb.QuestTrack
	Watches []Watch
	// Offers are the quests an NPC can give (AVAILABLE, by accept_npc_id)
	// or take (COMPLETABLE, by submit_npc_id) now (NpcServiceMenu.quests).
	Offers []Offer
	// Triggers are the entries that accept a TRIGGERABLE quest now (its
	// accept_trigger_landmark_id or accept_trigger_region_id; P2-B20,
	// ISS-362), each once: the world asks the book about an entry only when
	// it is listed.
	Triggers []Watch
}

// Offer is one NPC menu quest: NPC is the npc_id offering it.
type Offer struct {
	NPC   string
	Entry *pb.NpcQuestEntry
}

// BookDeps are the Book's collaborators; Events and Log are optional.
type BookDeps struct {
	Pool   *pgxpool.Pool
	Rules  Rules
	Clock  clock.Clock
	Events telemetry.Emitter
	Log    *slog.Logger
	// Exec runs the accept triggers' QUEST_ACCEPT (P2-B20); nil disables
	// the triggers.
	Exec Executor
}

// Book reads quest logs and records the world's events, outside every map
// loop: one short transaction each.
type Book struct{ d BookDeps }

// NewBook checks the dependencies.
func NewBook(d BookDeps) (*Book, error) {
	if d.Pool == nil || d.Clock == nil || d.Rules.quests == nil {
		return nil, errors.New("quest: NewBook needs Pool, Rules and Clock")
	}
	if d.Events == nil {
		d.Events = telemetry.Nop{}
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Book{d: d}, nil
}

// States derives every configured quest's state for the character: the
// live instance's state; COMPLETED once an instance completed; HIDDEN
// until every prerequisite quest is COMPLETED and every prerequisite
// landmark discovered (P2-B20); then TRIGGERABLE for a quest with an
// accept trigger, AVAILABLE otherwise (Quest.derive).
func (r Rules) States(ctx context.Context, q questdb.Querier, character int64) (map[string]State, error) {
	live, err := questdb.Live(ctx, q, character, false)
	if err != nil {
		return nil, err
	}
	done, err := questdb.Completed(ctx, q, character)
	if err != nil {
		return nil, err
	}
	found, err := questdb.Discovered(ctx, q, character, r.gateLandmarks)
	if err != nil {
		return nil, err
	}
	out := make(map[string]State, len(r.quests))
	for id, qu := range r.quests {
		if done[id] {
			out[id] = Completed
			continue
		}
		out[id] = qu.derive(done, found)
	}
	for _, in := range live {
		out[in.QuestID] = State(in.State)
	}
	return out, nil
}

// Log reads the character's quest log in one read-only snapshot.
func (b *Book) Log(ctx context.Context, character int64) (Log, error) {
	var out Log
	err := pgx.BeginTxFunc(ctx, b.d.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(q pgx.Tx) error {
			var err error
			out, err = b.read(ctx, q, character)
			return err
		})
	if err != nil {
		return Log{}, fmt.Errorf("quest: log of %d: %w", character, err)
	}
	return out, nil
}

func (b *Book) read(ctx context.Context, q pgx.Tx, character int64) (Log, error) {
	r := b.d.Rules
	v, err := questdb.LogVersion(ctx, q, character)
	if err != nil {
		return Log{}, err
	}
	live, err := questdb.Live(ctx, q, character, false)
	if err != nil {
		return Log{}, err
	}
	objs, err := questdb.Objectives(ctx, q, ids(live), false)
	if err != nil {
		return Log{}, err
	}
	pins, err := questdb.Pins(ctx, q, character, false)
	if err != nil {
		return Log{}, err
	}
	class, err := questdb.ClassOf(ctx, q, character) // faction-view screens show this class's line (P2-B19)
	if err != nil {
		return Log{}, err
	}
	bar := r.arrange(live, pins)
	live = barOrder(live, bar)
	out := Log{Version: v}
	seen := map[Watch]bool{}
	for _, in := range live {
		tr, ws, err := r.track(in, objs[in.ID], bar[in.ID], class)
		if err != nil {
			return Log{}, err
		}
		out.Tracks = append(out.Tracks, tr)
		for _, w := range ws {
			if !seen[w] {
				seen[w] = true
				out.Watches = append(out.Watches, w)
			}
		}
	}
	st, err := r.States(ctx, q, character)
	if err != nil {
		return Log{}, err
	}
	out.Offers = r.offers(st, live, class)
	out.Triggers = r.triggers(st)
	choices, err := r.choiceOffers(live, objs, class)
	if err != nil {
		return Log{}, err
	}
	out.Offers = append(out.Offers, choices...)
	return out, nil
}

// track is one live instance as QuestTrack, with what it waits for. Every
// in-progress quest is in the log (untracked ones keep their progress);
// p is its place on the quest bar (arrange; 14 §3, ISS-325, ISS-326);
// class picks the faction-view lines (P2-B19).
func (r Rules) track(in questdb.Instance, objs []questdb.Objective, p placement, class string) (*pb.QuestTrack,
	[]Watch, error) {
	tr := &pb.QuestTrack{QuestId: in.QuestID, State: stateProto(State(in.State)), Kind: kindProto(in.QuestType),
		TitleKey: in.TitleKey, Tracked: p.tracked, TrackOrder: uint32(p.order), Pinned: p.pinned}
	r.fillSubmit(tr) // P2-S07f 补: resolved at bind
	locked, err := lockedSet(objs)
	if err != nil {
		return nil, nil, err
	}
	var ws []Watch
	for _, o := range objs {
		s, err := specOf(o)
		if err != nil {
			return nil, nil, err
		}
		po := &pb.QuestObjective{ObjectiveId: o.ID, DescKey: o.DescKey, Current: o.Progress, Required: o.Target,
			Done: o.Done(), HintKey: r.hints[o.ID], PrerequisiteObjectiveIds: s.Prereqs, Locked: locked[o.ID]}
		if tg, ok := r.targets[o.ID]; ok { // P2-S07f: resolved at bind
			po.InteractMarkerId = tg.MarkerID
			if tg.MapID != "" {
				po.TargetMapId, po.TargetPosition = tg.MapID, &pb.Vec2{XMm: int32(tg.X), YMm: int32(tg.Y)}
			}
		}
		if o.EventType == TypeChoice {
			po.Dialogue = r.DialogueFor(s.DialogueID, class)
			po.FactionViews = r.FactionViews(s.DialogueID) // all lines, read-only (P2-B19)
		}
		tr.Objectives = append(tr.Objectives, po)
		if o.Done() || locked[o.ID] || in.State != string(Active) { // a locked objective is not watched (P2-B21)
			continue
		}
		w, err := watches(o)
		if err != nil {
			return nil, nil, err
		}
		ws = append(ws, w...)
	}
	return tr, ws, nil
}

// offers are the NPC menu quests: AVAILABLE ones with an accept NPC (in
// configuration order, with the accept dialogue and the required node)
// and COMPLETABLE ones with a submit NPC (with the submit dialogue,
// P2-S07e); class picks the faction-view lines (P2-B19).
func (r Rules) offers(st map[string]State, live []questdb.Instance, class string) []Offer {
	var out []Offer
	for _, id := range r.order {
		qu := r.quests[id]
		if st[id] != Available || qu.AcceptNPC == "" {
			continue
		}
		out = append(out, Offer{NPC: qu.AcceptNPC, Entry: &pb.NpcQuestEntry{QuestId: id,
			State: pb.QuestState_QUEST_STATE_AVAILABLE, Kind: kindProto(qu.Type), TitleKey: qu.TitleKey,
			Dialogue: r.DialogueFor(qu.AcceptDialogue, class), RequiredNode: uint32(qu.RequiredNode)}})
	}
	for _, in := range live {
		qu, ok := r.quests[in.QuestID]
		if in.State != string(Completable) || !ok || qu.SubmitNPC == "" {
			continue
		}
		out = append(out, Offer{NPC: qu.SubmitNPC, Entry: &pb.NpcQuestEntry{QuestId: in.QuestID,
			State: pb.QuestState_QUEST_STATE_COMPLETABLE, Kind: kindProto(in.QuestType), TitleKey: in.TitleKey,
			Dialogue: r.DialogueFor(qu.SubmitDialogue, class)}})
	}
	return out
}

// choiceOffers are the in-progress menu entries (P2-S07f): an ACTIVE
// quest with an unfinished CHOICE objective is listed at the speaker of
// that objective's first screen, with the objective's dialogue (options
// included), so the client can send DialogueChoose; only the first such
// objective (objective order) of a quest. class picks the faction-view
// lines (P2-B19).
func (r Rules) choiceOffers(live []questdb.Instance, objs map[int64][]questdb.Objective, class string) ([]Offer,
	error) {
	var out []Offer
	for _, in := range live {
		if in.State != string(Active) {
			continue
		}
		locked, err := lockedSet(objs[in.ID])
		if err != nil {
			return nil, err
		}
		for _, o := range objs[in.ID] {
			if o.EventType != TypeChoice || o.Done() || locked[o.ID] { // a locked choice is not offered (P2-B21)
				continue
			}
			sp, err := specOf(o)
			if err != nil {
				return nil, err
			}
			d, ok := r.dialogues[sp.DialogueID]
			if !ok || d.speaker == "" {
				break
			}
			out = append(out, Offer{NPC: d.speaker, Entry: &pb.NpcQuestEntry{QuestId: in.QuestID,
				State: pb.QuestState_QUEST_STATE_ACTIVE, Kind: kindProto(in.QuestType), TitleKey: in.TitleKey,
				Dialogue: r.DialogueFor(sp.DialogueID, class)}})
			break
		}
	}
	return out, nil
}

// Record counts one world event in its own transaction (P2-S04: one
// transaction per event, idempotent by root event and objective) and
// emits the committed events. changed reports whether an objective moved
// or an entry's accept trigger accepted a quest (P2-B20: first, in the
// acceptance's own transaction, which already counts the landmark).
func (b *Book) Record(ctx context.Context, ev Event) (bool, error) {
	if ev.At.IsZero() {
		ev.At = b.d.Clock.Now()
	}
	accepted := b.trigger(ctx, ev)
	var a Applied
	err := pgx.BeginTxFunc(ctx, b.d.Pool, pgx.TxOptions{}, func(q pgx.Tx) error {
		var err error
		a, err = Apply(ctx, q, ev)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("quest: record %s %s for %d: %w", ev.Kind, ev.Ref, ev.Character, err)
	}
	Announce(b.d.Events, b.d.Log, a.Events)
	return a.Changed || accepted, nil
}

// Announce emits committed events; a refused one is logged.
func Announce(out telemetry.Emitter, log *slog.Logger, evs []telemetry.Event) {
	for _, ev := range evs {
		if err := out.Emit(ev); err != nil {
			log.Warn("quest: event refused", slog.String("event", ev.Name), slog.String("error", err.Error()))
		}
	}
}

var kinds = map[string]pb.QuestKind{"MAIN": pb.QuestKind_QUEST_KIND_MAIN, "SIDE": pb.QuestKind_QUEST_KIND_SIDE,
	"TUTORIAL": pb.QuestKind_QUEST_KIND_TUTORIAL}

// kindProto maps quests.type to QuestKind; the types the protocol has no
// kind for are UNSPECIFIED.
func kindProto(t string) pb.QuestKind { return kinds[t] }

func stateProto(s State) pb.QuestState {
	return pb.QuestState(pb.QuestState_value["QUEST_STATE_"+string(s)])
}
