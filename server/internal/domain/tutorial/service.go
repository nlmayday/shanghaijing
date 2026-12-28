package tutorial

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Executor runs asset commands (asset/tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
}

// Previews lists what a bundle grants a class (domain/reward Rules.Preview).
type Previews func(bundleID string, class build.ClassID) ([]*pb.RewardGrant, error)

// Deps are the Service's collaborators; Events, Markers and Log are
// optional.
type Deps struct {
	Pool     *pgxpool.Pool
	Rules    func() Rules
	Previews Previews
	Exec     Executor
	Clock    clock.Clock
	Events   telemetry.Emitter
	Markers  MarkerAt
	Log      *slog.Logger
}

// Service reads and moves tutorial progress outside every map loop: one
// short transaction per call, events after the commit.
type Service struct{ d Deps }

// NewService checks the dependencies.
func NewService(d Deps) (*Service, error) {
	if d.Pool == nil || d.Rules == nil || d.Previews == nil || d.Exec == nil || d.Clock == nil {
		return nil, errors.New("tutorial: NewService needs Pool, Rules, Previews, Exec and Clock")
	}
	if d.Events == nil {
		d.Events = telemetry.Nop{}
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{d: d}, nil
}

// snapshot is what one call read and wrote: the character's rows by flow,
// its class and node, and the events to announce after the commit.
type snapshot struct {
	rows   map[string]tutorialdb.Row
	class  build.ClassID
	node   int
	events []telemetry.Event
	// finished is the flow this call finished ("" for none): with no
	// other tutorial active, the update tells the client it ended.
	finished string
}

// read loads the rows, class and node of the character in q.
func read(ctx context.Context, q pgx.Tx, character int64) (*snapshot, error) {
	list, err := tutorialdb.List(ctx, q, character)
	if err != nil {
		return nil, err
	}
	class, node, err := itemdb.New(q).Wearer(ctx, character)
	if err != nil {
		return nil, err
	}
	sn := &snapshot{rows: map[string]tutorialdb.Row{}, class: build.ClassID(class), node: node}
	for _, r := range list {
		sn.rows[r.Tutorial] = r
	}
	return sn, nil
}

// in runs fn in one transaction and announces its events after the commit.
func (s *Service) in(ctx context.Context, character int64, fn func(q pgx.Tx, sn *snapshot) error) (*snapshot, error) {
	var sn *snapshot
	err := pgx.BeginTxFunc(ctx, s.d.Pool, pgx.TxOptions{}, func(q pgx.Tx) error {
		var err error
		if sn, err = read(ctx, q, character); err != nil {
			return err
		}
		return fn(q, sn)
	})
	if err != nil {
		return nil, fmt.Errorf("tutorial: character %d: %w", character, err)
	}
	for _, ev := range sn.events {
		if err := s.d.Events.Emit(ev); err != nil {
			s.d.Log.Warn("tutorial event not emitted", slog.String("event", ev.Name), slog.String("error", err.Error()))
		}
	}
	return sn, nil
}

// Enter starts the forced tutorial of a character that has no row and an
// optional one that is due, re-submits a delivery a crash left undone,
// and returns the active tutorial (a reconnect resumes its current step).
func (s *Service) Enter(ctx context.Context, character, account int64) (State, error) {
	rules := s.d.Rules()
	var st State
	sn, err := s.in(ctx, character, func(q pgx.Tx, sn *snapshot) error {
		f := rules.Forced()
		if _, ok := sn.rows[f.ID]; !ok {
			if err := sn.insert(ctx, q, start(f, character, account, s.d.Clock.Now()), f.Steps[0]); err != nil {
				return err
			}
		}
		if err := sn.startDue(ctx, q, rules, character, account, s.d.Clock.Now()); err != nil {
			return err
		}
		var err error
		st, err = s.state(ctx, q, rules, sn, account)
		return err
	})
	if err != nil {
		return State{}, err
	}
	st.Grant = s.ensureGrant(ctx, rules, sn, account, Spot{})
	st.Drop = s.liveDrop(ctx, character)
	return st, nil
}

// insert writes a new row and records its first step's started event.
func (sn *snapshot) insert(ctx context.Context, q pgx.Tx, r tutorialdb.Row, first Step) error {
	inserted, err := tutorialdb.Insert(ctx, q, r, r.StartedAt)
	if err != nil {
		return err
	}
	if !inserted {
		return fmt.Errorf("%w: %d %s started concurrently", tutorialdb.ErrStale, r.Character, r.Tutorial)
	}
	r.Version = 1
	sn.rows[r.Tutorial] = r
	sn.events = append(sn.events, startedEvent(r, first, r.StartedAt))
	return nil
}

// startDue starts the first optional flow the character's node unlocks
// and that never ran (a flow that starts on a world event waits for it,
// trigger.go), once the forced flow is finished and nothing else is
// active (one tutorial at a time).
func (sn *snapshot) startDue(ctx context.Context, q pgx.Tx, rules Rules, character, account int64, now time.Time) error {
	forced, ok := sn.rows[rules.Forced().ID]
	if !ok || forced.State == tutorialdb.StateActive || sn.active(rules) != "" {
		return nil
	}
	for _, f := range rules.Flows() {
		if _, ran := sn.rows[f.ID]; ran || f.Mode != ModeOptional || f.UnlockNode > sn.node || f.onEvent() {
			continue
		}
		return sn.insert(ctx, q, start(f, character, account, now), f.Steps[0])
	}
	return nil
}

// active is the flow shown now: the forced flow while it runs, else a
// replay, else the first active optional flow; "" for none.
func (sn *snapshot) active(rules Rules) string {
	forced := rules.Forced().ID
	if r, ok := sn.rows[forced]; ok && r.State == tutorialdb.StateActive {
		return forced
	}
	first := ""
	for _, f := range rules.Flows() {
		r, ok := sn.rows[f.ID]
		if !ok || r.State != tutorialdb.StateActive {
			continue
		}
		if r.Replay {
			return f.ID
		}
		if first == "" {
			first = f.ID
		}
	}
	return first
}

// state is the active tutorial with its skip offer: only a forced flow
// that is not a replay, on an account another character of which
// completed it (14 §7.2, CORE-009).
func (s *Service) state(ctx context.Context, q pgx.Tx, rules Rules, sn *snapshot, account int64) (State, error) {
	st, err := s.stateOf(ctx, q, rules, sn, account)
	st.Version = sn.version()
	st.Watch.Triggers = sn.triggers(rules)
	return st, err
}

// version is the sum of the character's row versions: every committed
// change raises it (rows are never deleted).
func (sn *snapshot) version() int64 {
	var v int64
	for _, r := range sn.rows {
		v += r.Version
	}
	return v
}

func (s *Service) stateOf(ctx context.Context, q pgx.Tx, rules Rules, sn *snapshot, account int64) (State, error) {
	id := sn.active(rules)
	if id == "" && sn.finished != "" {
		return State{Update: &pb.TutorialStepUpdate{FlowId: sn.finished}}, nil
	}
	if id == "" {
		return State{}, nil
	}
	f, _ := rules.Flow(id)
	r := sn.rows[id]
	st := rules.view(f, r, s.d.Markers)
	if f.Mode != ModeForced || r.Replay || !f.SkipAll {
		return st, nil
	}
	done, err := tutorialdb.AccountCompleted(ctx, q, account, r.Character, f.ID)
	if err != nil || !done {
		return st, err
	}
	grants, err := s.d.Previews(f.SkipBundle, sn.class)
	if err != nil {
		return State{}, err
	}
	st.Update.SkipOffer = &pb.TutorialSkipOffer{Grants: grants}
	return st, nil
}

// ensureGrant submits the delivery of the active forced step when the
// flow has reached a step with a bundle and nothing was delivered yet
// (the first try, or a retry after a crash). A failure is logged: the
// next Enter or Record submits again under the same request ID. at is
// where the player stood when the step before completed (ISS-331: the
// weapon drops there); a retry without a position delivers to the bag.
func (s *Service) ensureGrant(ctx context.Context, rules Rules, sn *snapshot, account int64, at Spot) *pb.AssetCommandResult {
	f := rules.Forced()
	r, ok := sn.rows[f.ID]
	if !ok || r.State != tutorialdb.StateActive || r.Replay || r.GrantRequestID != "" {
		return nil
	}
	for _, st := range f.Steps[:r.Step] {
		if st.GrantBundle == "" {
			continue
		}
		cmd, err := tx.NewServerCommand(tx.ScopeCharacter, r.Character, account, pb.AssetOperation_ASSET_OPERATION_TUTORIAL_GRANT,
			GrantRequestID(r.Character, f.ID), &pb.TutorialGrant{FlowId: f.ID, StepId: st.ID}, s.d.Clock.Now())
		if err == nil {
			cmd.Spot = at
			res := s.d.Exec.Execute(ctx, cmd).Result
			if res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
				return res
			}
			err = fmt.Errorf("result %s %s", res.GetResult(), res.GetErrorCode())
		}
		s.d.Log.Warn("tutorial delivery not made", slog.Int64("character_id", r.Character),
			slog.String("tutorial_id", f.ID), slog.String("error", err.Error()))
		return nil
	}
	return nil
}

// liveDrop is the character's tutorial weapon still on the ground (nil
// for none, or when the read fails: logged, the loop that holds it keeps
// it and its expiry still claims it).
func (s *Service) liveDrop(ctx context.Context, character int64) *lootplan.GroundDropRecord {
	recs, err := lootdb.LiveTutorialDrops(ctx, s.d.Pool, character)
	if err != nil {
		s.d.Log.Warn("tutorial drop not read", slog.Int64("character_id", character), slog.String("error", err.Error()))
		return nil
	}
	if len(recs) == 0 {
		return nil
	}
	return &recs[0]
}
