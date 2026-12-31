package tx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Config are the executor's engineering parameters. Values come from
// configuration, never from code: CommitTimeout is
// asset_tx.commit_timeout_ms (05_technology/01 §4.1); ResultRetention is
// how long a stored result stays queryable (ISS-245).
type Config struct {
	CommitTimeout   time.Duration
	ResultRetention time.Duration
}

// Deps are the executor's collaborators.
type Deps struct {
	Store    Store
	Registry *Registry
	Clock    clock.Clock
	IDs      id.Generator
	// ConfigHash returns the active configuration hash.
	ConfigHash func() string
	Events     telemetry.Emitter // nil: telemetry.Nop
	Log        *slog.Logger      // nil: slog.Default()
	Config     Config
	// BeforeCommit is a fault-injection point for tests: it runs after the
	// result row was written and before the commit; an error rolls back.
	BeforeCommit func(ctx context.Context, cmd Command) error
}

// Executor runs asset commands.
type Executor struct {
	d        Deps
	lanes    *lanes
	inflight *inflight
}

// NewExecutor checks the dependencies.
func NewExecutor(d Deps) (*Executor, error) {
	if d.Store == nil || d.Registry == nil || d.Clock == nil || d.IDs == nil || d.ConfigHash == nil {
		return nil, errors.New("tx: NewExecutor needs Store, Registry, Clock, IDs and ConfigHash")
	}
	if d.Config.CommitTimeout <= 0 || d.Config.ResultRetention <= 0 {
		return nil, errors.New("tx: CommitTimeout and ResultRetention must be positive (from configuration)")
	}
	if d.Events == nil {
		d.Events = telemetry.Nop{}
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Executor{d: d, lanes: newLanes(), inflight: newInflight()}, nil
}

// Reply is the result of one Execute.
type Reply struct {
	Result *pb.AssetCommandResult
	// Replayed: the stored result of an earlier execution was returned.
	Replayed bool
	// Seq is the command's place in its initiator's lane (1, 2, …): the
	// commands of one character commit in this order (05_technology/02 §1.1
	// character_asset_seq); other characters run in parallel.
	Seq uint64
	// Stages are the business transaction's stage durations.
	Stages Stages
}

// Execute runs one command to its result. It never returns an error: every
// failure is one of the five results. Only a command without a usable key
// is answered without the result table; every other FAILED_FINAL or
// REJECTED, including a command no handler serves, is stored, so a resend
// and the result query get the same answer (00008; 05_technology/02 §2).
func (e *Executor) Execute(ctx context.Context, cmd Command) Reply {
	if err := cmd.validate(); err != nil {
		return e.unstored(ctx, cmd, FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), "", err)
	}
	defer e.inflight.add(cmd.Key)()
	seq, release, err := e.lanes.acquire(ctx, laneKey{scope: cmd.Scope, actor: cmd.Actor})
	if err != nil {
		rep := e.unstored(ctx, cmd, retry(pb.ErrorCode_ERROR_CODE_ASSET_LOCK_TIMEOUT), "", err)
		rep.Seq = seq
		return rep
	}
	defer release()
	rep := e.serve(ctx, cmd)
	rep.Seq = seq
	return rep
}

// serve runs a command that holds its lane: replay, refusals that need no
// transaction, configuration check, then the transaction.
func (e *Executor) serve(ctx context.Context, cmd Command) Reply {
	rec, found, err := e.d.Store.Lookup(ctx, cmd.Key)
	if err != nil {
		return e.unstored(ctx, cmd, retry(pb.ErrorCode_ERROR_CODE_UNAVAILABLE), "", err)
	}
	if found {
		return e.fromRecord(ctx, cmd, rec)
	}
	cfg := e.d.ConfigHash()
	h, out, cause := e.admit(cmd)
	if out.Status != "" {
		return e.final(ctx, cmd, out, cfg, cause)
	}
	if cmd.ConfigHashSeen != "" && cmd.ConfigHashSeen != cfg {
		return e.final(ctx, cmd, Reject(pb.ErrorCode_ERROR_CODE_ASSET_CONFIG_CHANGED), cfg)
	}
	return e.run(ctx, cmd, h, cfg)
}

// admit finds the command's handler, or the stored refusal it gets instead:
// REJECTED for a map loop's refusal, FAILED_FINAL for a malformed body, an
// operation no handler serves, or a scope the handler does not take.
func (e *Executor) admit(cmd Command) (Handler, Outcome, error) {
	if cmd.Refused != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return Handler{}, Reject(cmd.Refused), nil
	}
	if cmd.Malformed != nil {
		return Handler{}, FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), cmd.Malformed
	}
	h, ok := e.d.Registry.Lookup(cmd.Operation)
	if !ok {
		return Handler{}, FailFinal(pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED), nil
	}
	if h.ServerOnly && (cmd.Body != nil || cmd.Payload == nil) {
		return Handler{}, FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT),
			fmt.Errorf("%w: %s is built by the server only", ErrInvalid, cmd.Operation)
	}
	if h.Scope != cmd.Scope || (!h.PerSubKey && cmd.SubKey != "") {
		return Handler{}, FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT),
			fmt.Errorf("%w: %s is a %s command", ErrInvalid, cmd.Operation, h.Scope)
	}
	return h, Outcome{}, nil
}

// fromRecord answers with a stored result, or REQUEST_ID_REUSED when the
// body differs from the one stored (not stored itself).
func (e *Executor) fromRecord(ctx context.Context, cmd Command, rec Record) Reply {
	if rec.RequestHash != cmd.RequestHash {
		return e.unstored(ctx, cmd, Reject(pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED), rec.ConfigHash, nil)
	}
	var r pb.AssetCommandResult
	if err := proto.Unmarshal(rec.Result, &r); err != nil {
		return e.unstored(ctx, cmd, FailFinal(pb.ErrorCode_ERROR_CODE_ASSET_INVARIANT_FROZEN), rec.ConfigHash,
			fmt.Errorf("%w: stored result unreadable: %w", ErrInvariant, err))
	}
	e.logResult(ctx, cmd, &r, rec.ConfigHash, nil, true)
	return Reply{Result: &r, Replayed: true}
}

// Query answers AssetResultQuery for a key (P2-S07b semantics): FOUND with
// the stored result, IN_PROGRESS while the command runs here or when the
// store cannot be read, NOT_FOUND with ASSET_REQUEST_UNKNOWN otherwise. A
// key without a sub key that has no row of its own also finds the
// request's per-sub-key results (pickups) merged into one (ISS-409,
// querySubKeys).
func (e *Executor) Query(ctx context.Context, k Key) *pb.AssetResultQueryReply {
	reply := &pb.AssetResultQueryReply{RequestId: k.RequestID, Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS}
	if e.inflight.has(k) {
		return reply
	}
	rec, found, err := e.d.Store.Lookup(ctx, k)
	if err != nil {
		e.d.Log.WarnContext(ctx, "asset result query: store unreadable", slog.String("request_id", k.RequestID),
			slog.Int64("actor", k.Actor), slog.String("error", err.Error()))
		return reply
	}
	if !found && k.SubKey == "" {
		return e.querySubKeys(ctx, k)
	}
	if !found {
		return notFound(k)
	}
	var r pb.AssetCommandResult
	if err := proto.Unmarshal(rec.Result, &r); err != nil {
		e.d.Log.ErrorContext(ctx, "asset result query: stored result unreadable", slog.String("request_id", k.RequestID),
			slog.Int64("actor", k.Actor), slog.String("error", err.Error()))
		return reply
	}
	reply.Status, reply.Result = pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND, &r
	return reply
}
