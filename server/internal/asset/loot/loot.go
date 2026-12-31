// Package loot is the asset kernel side of the kill settlement contract
// (P2-B06; server/internal/world/loot/CONTRACT.md §7): the settlement
// transaction, the pickup command, the ground expiry and the live drop
// query behind world/port.KillSettler and world/port.GroundLoot. The world
// adapter (port types, *port.Error) lives in cmd/shj-gameserver, because
// asset never imports world (AGENTS.md §5).
//
//   - SettleKill: one transaction per death, keyed by the death event ID:
//     the settlement row, every instance on the ground with its drop row,
//     the spirit stone and cultivation entries, the loot audit, the kill
//     hook (P2-B13). A plan the configuration does not allow is refused
//     whole and writes nothing.
//   - Pickup: the PICKUP asset command through the asset executor, so it
//     runs after the character's other asset commands; one drop per
//     command, idempotent by (character, request ID, drop ID).
//   - Expire: one transaction per drop, idempotent by drop ID.
//
// Pickup and expiry lock the ground_drops row first (then the instance and
// the containers), so the two never both close a drop.
package loot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Refusal is a definite failure: nothing was written. The world adapter
// turns it into a *port.Error with the same code. Any other error leaves
// the outcome unknown, and the world resends with the same key.
type Refusal struct {
	Code   pb.ErrorCode
	Detail string
}

func (r *Refusal) Error() string { return fmt.Sprintf("loot: %s: %s", r.Code, r.Detail) }

func refuse(code pb.ErrorCode, format string, args ...any) error {
	return &Refusal{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// Executor runs asset commands (asset/tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
}

// Accounts resolves a character's account outside any transaction
// (persist/itemdb.Store.AccountOf on the pool); 0 when there is none.
type Accounts interface {
	AccountOf(ctx context.Context, character int64) (int64, error)
}

// KillHook is the kill-type quest progress hook (P2-B13): it runs inside
// the settlement transaction after everything else was written; an error
// rolls the settlement back. The events it returns are emitted after the
// commit as they are (the hook fills Account and TestMarked). Nil is no
// hook.
type KillHook interface {
	OnKill(ctx context.Context, q tx.Querier, plan Settled) ([]telemetry.Event, error)
}

// Cultivator posts one cultivation entry inside the settlement
// transaction (P2-B09: domain/realm, wired in cmd/shj-gameserver). It
// returns the written entry and the events to emit after the commit
// (progress.cultivation.changed and progress.node.reached; the service
// fills Account and TestMarked).
type Cultivator interface {
	Credit(ctx context.Context, q tx.Querier, c lootdb.Cultivation) (lootdb.Posted, []telemetry.Event, error)
}

// Settled is what the kill hook sees of a committed-to-be settlement.
type Settled struct {
	DeathEvent string
	MonsterID  string
	MapID      string
	Eligible   []int64 // qualified characters, ascending
	// Rewardless: the death granted nothing at all (no stone, no
	// cultivation, no drop). Kill objectives do not count it (14 §5).
	Rewardless bool
	At         time.Time
}

// Deps are the service's collaborators.
type Deps struct {
	Pool     *pgxpool.Pool
	Exec     Executor // runs PICKUP; the handler is added by Register
	Accounts Accounts
	Ledger   *wallet.Ledger
	Tests    wallet.TestAccounts
	Catalog  Catalog
	Clock    clock.Clock
	IDs      id.Generator
	Events   telemetry.Emitter // nil: telemetry.Nop
	Log      *slog.Logger      // nil: slog.Default()
	KillHook KillHook          // nil: none until P2-B13
	// Cultivator posts each recipient's cultivation in the settlement
	// transaction and moves its realm node (domain/realm, P2-B09). Nil
	// posts the entry without moving the node (the P2-B06 behaviour, kept
	// for tests that do not care about growth).
	Cultivator Cultivator
	// CommitTimeout bounds the settlement and expiry transactions
	// (asset_tx.commit_timeout_ms).
	CommitTimeout time.Duration
	// BeforeCommit is a fault-injection point for tests: it runs before
	// the settlement or expiry commit; an error rolls back.
	BeforeCommit func(ctx context.Context) error
	// Decorate fills the configuration-derived view fields (item class,
	// allowed classes, store blocks, name keys: domain/inventory Catalog,
	// the commit pool's Decorate) in the views of every pickup answer
	// (ISS-410). It runs on the caller's goroutine, outside any map loop.
	// Nil leaves the views as the transaction built them.
	Decorate func(v *pb.AssetViewSync)
	// Timer records the stage latencies of every Pickup call (总指挥
	// 2026-12-31; commitpool.StageRecorder, listed as LOOT_PICKUP). It runs
	// on the caller's goroutine, never on a map loop. Nil records nothing.
	Timer PickupTimer
}

// PickupTimer records pickup stage latencies (gmapi README "资产命令分阶段
// 耗时"): queue and total from the loop's hand-out, one executor call, and
// the business transaction stages the executor reached. It must not
// allocate.
type PickupTimer interface {
	Queue(d time.Duration)
	Exec(d time.Duration)
	Transaction(st tx.Stages)
	Total(d time.Duration)
}

// Service implements the settlement, pickup, expiry and live drop query.
type Service struct{ d Deps }

// New checks the dependencies.
func New(d Deps) (*Service, error) {
	if d.Pool == nil || d.Exec == nil || d.Accounts == nil || d.Ledger == nil || d.Tests == nil || d.Catalog == nil ||
		d.Clock == nil || d.IDs == nil {
		return nil, errors.New("loot: New needs Pool, Exec, Accounts, Ledger, Tests, Catalog, Clock and IDs")
	}
	if d.CommitTimeout <= 0 {
		return nil, errors.New("loot: CommitTimeout must be positive (from configuration)")
	}
	if d.Events == nil {
		d.Events = telemetry.Nop{}
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{d: d}, nil
}

// inTx runs fn in one transaction bounded by the commit timeout. fn's
// error rolls back; a commit error is returned as is (outcome unknown).
func (s *Service) inTx(ctx context.Context, fn func(ctx context.Context, q pgx.Tx) error) error {
	tctx, cancel := context.WithTimeout(ctx, s.d.CommitTimeout)
	defer cancel()
	t, err := s.d.Pool.Begin(tctx)
	if err != nil {
		return fmt.Errorf("loot: begin: %w", err)
	}
	defer func() { _ = t.Rollback(context.WithoutCancel(tctx)) }()
	if err := fn(tctx, t); err != nil {
		return err
	}
	if s.d.BeforeCommit != nil {
		if err := s.d.BeforeCommit(tctx); err != nil {
			return err
		}
	}
	if err := t.Commit(tctx); err != nil {
		return fmt.Errorf("loot: commit: %w", err)
	}
	return nil
}

func (s *Service) emit(ev telemetry.Event) {
	if err := s.d.Events.Emit(ev); err != nil {
		s.d.Log.Warn("loot: event refused", slog.String("event", ev.Name), slog.String("error", err.Error()))
	}
}
