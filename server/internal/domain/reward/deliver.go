package reward

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// eventCompleted is the quest domain's event of an instance reaching
// COMPLETABLE (emitted after the progress commit).
const eventCompleted = "quest.instance.completed"

// triggerQueue bounds the completions waiting for the worker; a full queue
// drops the trigger, and the delivery before the next quest log read
// catches up.
const triggerQueue = 1024

// Executor runs an asset command (asset/tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
}

// DelivererDeps are the Deliverer's collaborators.
type DelivererDeps struct {
	Pool     questdb.Querier
	Executor Executor
	Quests   Quests
	Clock    clock.Clock
	Log      *slog.Logger
}

// Deliverer delivers quests without a submit NPC on completion (完成即交付,
// 总指挥 2026-12-15): Watch sees the quest.instance.completed event every
// progress commit emits after it commits and queues the character; the
// worker (Start) submits a server-built QUEST_SUBMIT per COMPLETABLE
// instance under SubmitRequestID, so repeated triggers answer from the
// stored result. Deliver is also called before the quest log is read, as a
// fallback for a trigger that failed or was dropped.
type Deliverer struct {
	d         DelivererDeps
	queue     chan int64
	committed CommittedFunc
}

// CommittedFunc receives each automatic submit the deliverer committed,
// with its result. The submit went through no map's asset gate, so this is
// how the world learns of it (CultivationChanged, the asset views). It
// runs on the deliverer's goroutine and must not block.
type CommittedFunc func(character int64, res *pb.AssetCommandResult)

// OnCommitted installs the committed hook. Call it before Start and before
// the first Deliver.
func (d *Deliverer) OnCommitted(fn CommittedFunc) { d.committed = fn }

// NewDeliverer checks the dependencies.
func NewDeliverer(d DelivererDeps) (*Deliverer, error) {
	if d.Pool == nil || d.Executor == nil || d.Quests == nil || d.Clock == nil || d.Log == nil {
		return nil, errors.New("reward: NewDeliverer needs pool, executor, quests, clock and log")
	}
	return &Deliverer{d: d, queue: make(chan int64, triggerQueue)}, nil
}

// SubmitRequestID is the request ID of an instance's automatic submit.
func SubmitRequestID(instanceID int64) string {
	return "quest-submit:" + strconv.FormatInt(instanceID, 10)
}

// Watch passes every event on to next and queues the character of each
// completion for delivery. It never blocks.
func (d *Deliverer) Watch(next telemetry.Emitter) telemetry.Emitter {
	return watcher{next: next, d: d}
}

type watcher struct {
	next telemetry.Emitter
	d    *Deliverer
}

func (w watcher) Emit(ev telemetry.Event) error {
	err := w.next.Emit(ev)
	if ev.Name == eventCompleted && ev.Character > 0 {
		select {
		case w.d.queue <- ev.Character:
		default:
			w.d.d.Log.Warn("reward: delivery trigger dropped", "character_id", ev.Character, "request_id", ev.RequestID)
		}
	}
	return err
}

// Start runs the trigger worker until ctx ends; the returned channel
// closes when it has stopped.
func (d *Deliverer) Start(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case c := <-d.queue:
				if err := d.DeliverCharacter(ctx, c); err != nil {
					d.d.Log.Warn("reward: delivery on completion failed", "character_id", c, "error", err)
				}
			}
		}
	}()
	return done
}

// DeliverCharacter is Deliver with the character's account read first.
func (d *Deliverer) DeliverCharacter(ctx context.Context, character int64) error {
	account, _, err := questdb.Owner(ctx, d.d.Pool, character)
	if err != nil {
		return err
	}
	if account == 0 {
		return fmt.Errorf("reward: character %d has no account", character)
	}
	return d.Deliver(ctx, character, account)
}

// Deliver submits the character's COMPLETABLE (or REWARDING) quests that
// have no submit NPC. A refused submit is logged, not returned: the next
// trigger retries it.
func (d *Deliverer) Deliver(ctx context.Context, character, account int64) error {
	live, err := questdb.Live(ctx, d.d.Pool, character, false)
	if err != nil {
		return err
	}
	for _, in := range live {
		npc, ok := d.d.Quests.SubmitNPC(in.QuestID)
		if !ok || npc != "" || (in.State != stateCompletable && in.State != stateRewarding) {
			continue
		}
		cmd, err := tx.NewServerCommand(tx.ScopeCharacter, character, account,
			pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT, SubmitRequestID(in.ID), &pb.QuestSubmit{QuestId: in.QuestID},
			d.d.Clock.Now())
		if err != nil {
			return err
		}
		rep := d.d.Executor.Execute(ctx, cmd)
		if r := rep.Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			d.d.Log.Warn("reward: automatic submit not done", "character_id", character, "request_id", cmd.RequestID,
				"result", r.GetResult().String(), "error_code", r.GetErrorCode().String())
			continue
		}
		if d.committed != nil && !rep.Replayed {
			d.committed(character, rep.Result)
		}
	}
	return nil
}
