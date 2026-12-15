package realm

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Reader reads a character's growth for the world (on entering it and
// after a committed change), outside every map loop. When the stored
// progress no longer matches the configured thresholds (a threshold was
// lowered), it settles it again in one transaction first: the cultivation
// already held fills the new thresholds; a raised threshold never takes a
// reached node back.
//
// A resettle cut by a boundary or the last node writes the cut as an
// ADJUST entry (P2-B09c a)), with entry IDs from IDs and the bound
// configuration's hash.
type Reader struct {
	pool       *pgxpool.Pool
	rules      Rules
	clk        clock.Clock
	ids        id.Generator
	configHash string
	events     telemetry.Emitter
	tests      TestAccounts
	log        *slog.Logger
}

// TestAccounts tells test accounts (persist/accountdb).
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// ReaderDeps are the Reader's collaborators; Events and Log are optional.
type ReaderDeps struct {
	Pool       *pgxpool.Pool
	Rules      Rules
	Clock      clock.Clock
	IDs        id.Generator
	ConfigHash string
	Tests      TestAccounts
	Events     telemetry.Emitter
	Log        *slog.Logger
}

// NewReader checks the dependencies.
func NewReader(d ReaderDeps) (*Reader, error) {
	if d.Pool == nil || d.Clock == nil || d.IDs == nil || d.ConfigHash == "" || d.Tests == nil ||
		len(d.Rules.Params.Nodes) == 0 {
		return nil, fmt.Errorf("realm: NewReader needs Pool, Rules, Clock, IDs, ConfigHash and Tests")
	}
	if d.Events == nil {
		d.Events = telemetry.Nop{}
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Reader{pool: d.Pool, rules: d.Rules, clk: d.Clock, ids: d.IDs, configHash: d.ConfigHash, events: d.Events,
		tests: d.Tests, log: d.Log}, nil
}

// State reads character's growth, settling it again first when needed.
func (rd *Reader) State(ctx context.Context, character int64) (State, error) {
	row, _, err := progressdb.Read(ctx, rd.pool, character)
	if err != nil {
		return State{}, err
	}
	pr := rrealm.Progress{Node: build.Node(row.Node), Cultivation: row.Cultivation}
	s, err := rrealm.Settle(rd.rules.Params, pr)
	if err != nil {
		return State{}, fmt.Errorf("realm: settle %d: %w", character, err)
	}
	if s.Progress == pr {
		return rd.rules.state(pr, row.Version)
	}
	return rd.resettle(ctx, character)
}

// resettle settles the locked row again and writes it.
func (rd *Reader) resettle(ctx context.Context, character int64) (State, error) {
	now := rd.clk.Now()
	var st State
	var evs []telemetry.Event
	err := pgx.BeginTxFunc(ctx, rd.pool, pgx.TxOptions{}, func(q pgx.Tx) error {
		row, err := progressdb.Lock(ctx, q, character, now)
		if err != nil {
			return err
		}
		s, err := rrealm.Settle(rd.rules.Params, rrealm.Progress{Node: build.Node(row.Node), Cultivation: row.Cultivation})
		if err != nil {
			return fmt.Errorf("realm: settle %d: %w", character, err)
		}
		v, err := progressdb.Save(ctx, q, character, int(s.Node), s.Cultivation, now)
		if err != nil {
			return err
		}
		key := resettleKey(character, v)
		if err := adjust(ctx, q, adjustment{entryID: int64(rd.ids.Next()), character: character, settled: s,
			business: key, root: key, configHash: rd.configHash, at: now}); err != nil {
			return err
		}
		a := arrival{character: character, at: now, cause: CauseResettle, request: key, root: key}
		first, err := rd.rules.reach(ctx, q, a, s.Reached)
		if err != nil {
			return err
		}
		evs = evs[:0]
		for _, n := range first {
			evs = append(evs, a.event(n))
		}
		st, err = rd.rules.state(s.Progress, v)
		return err
	})
	if err != nil {
		return State{}, fmt.Errorf("realm: resettle %d: %w", character, err)
	}
	rd.announce(ctx, character, evs)
	return st, nil
}

// resettleKey is the request and root of a resettle: the character and
// the version it wrote.
func resettleKey(character, version int64) string {
	return fmt.Sprintf("resettle:%d:%d", character, version)
}

// announce emits committed events with the account and its test mark.
func (rd *Reader) announce(ctx context.Context, character int64, evs []telemetry.Event) {
	if len(evs) == 0 {
		return
	}
	acct, test, err := rd.owner(ctx, character)
	if err != nil {
		rd.log.Warn("realm: owner not read; node events not sent", slog.Int64("character_id", character),
			slog.String("error", err.Error()))
		return
	}
	for _, ev := range evs {
		ev.Account, ev.TestMarked = acct, test
		if err := rd.events.Emit(ev); err != nil {
			rd.log.Warn("realm: event refused", slog.String("event", ev.Name), slog.String("error", err.Error()))
		}
	}
}

func (rd *Reader) owner(ctx context.Context, character int64) (int64, bool, error) {
	acct, err := progressdb.AccountOf(ctx, rd.pool, character)
	if err != nil {
		return 0, false, err
	}
	test, err := rd.tests.IsTestAccount(ctx, acct)
	return acct, test, err
}
