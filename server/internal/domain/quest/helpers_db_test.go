package quest_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Integration tests of the quest domain on a temporary schema (persist
// README §3), with the asset executor as the game server wires it.

var t0 = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

const (
	acct  = int64(1)
	char  = int64(11)
	other = int64(12)
	cfg   = "cfg-1"
)

var errInjected = errors.New("injected commit failure")

// recorder keeps the events and checks each against the registry.
type recorder struct {
	mu      sync.Mutex
	reg     *telemetry.Registry
	evs     []telemetry.Event
	refused []error
}

func (r *recorder) Emit(ev telemetry.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.reg.Validate(&ev); err != nil {
		r.refused = append(r.refused, err)
	}
	r.evs = append(r.evs, ev)
	return nil
}

func (r *recorder) named(name string) []telemetry.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []telemetry.Event
	for _, ev := range r.evs {
		if ev.Name == name {
			out = append(out, ev)
		}
	}
	return out
}

func (r *recorder) check(t *testing.T) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, err := range r.refused {
		t.Errorf("event refused by the registry: %v", err)
	}
}

// snapshots is the reward side's snapshot of a bundle: a marker object
// naming it ("{}" for none).
type snapshots struct{}

func (snapshots) RewardSnapshot(bundleID string) ([]byte, error) {
	if bundleID == "" {
		return []byte("{}"), nil
	}
	return []byte(`{"id": "` + bundleID + `", "cultivation": 7}`), nil
}

type env struct {
	f      *persisttest.Fixture
	e      *tx.Executor
	ids    *id.Sequence
	clk    *clock.Fake
	rules  quest.Rules
	book   *quest.Book
	events *recorder
	failAt bool
	// npc is the npc_id the world resolves for the commands' NPC (tx.Command.NPC).
	npc string
}

func newEnv(t *testing.T) *env { return newEnvWith(t, testConfig()) }

// newEnvWith is newEnv over the given configuration.
func newEnvWith(t *testing.T, cfgSrc source) *env {
	t.Helper()
	return newEnvRules(t, bindTest(t, cfgSrc))
}

// newEnvRules is newEnv over already bound rules.
func newEnvRules(t *testing.T, rules quest.Rules) *env {
	t.Helper()
	f := persisttest.New(t)
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	v := &env{f: f, ids: id.NewSequence(50_000), clk: clock.NewFake(t0), rules: rules,
		events: &recorder{reg: reg}, npc: "npc_lu"}
	v.seed(t)
	treg := tx.NewRegistry()
	if err := quest.Register(treg, quest.Deps{Rules: v.rules, Rewards: snapshots{}}); err != nil {
		t.Fatal(err)
	}
	v.e, err = tx.NewExecutor(tx.Deps{Store: requestdb.New(f.Pool), Registry: treg, Clock: v.clk, IDs: v.ids,
		ConfigHash: func() string { return cfg }, Log: slog.New(slog.DiscardHandler), Events: v.events,
		BeforeCommit: func(context.Context, tx.Command) error {
			if v.failAt {
				return errInjected
			}
			return nil
		},
		Config: tx.Config{CommitTimeout: 10 * time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	v.book, err = quest.NewBook(quest.BookDeps{Pool: f.Pool, Rules: v.rules, Clock: v.clk, Events: v.events,
		Log: slog.New(slog.DiscardHandler), Exec: v.e})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.events.check(t) })
	return v
}

func (v *env) seed(t *testing.T) {
	t.Helper()
	v.exec(t, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, acct, t0)
	for i, c := range []int64{char, other} {
		v.exec(t, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, $3, 'qmj', $4, '{}', $4, $5, $5)`,
			c, acct, i, "c"+string(rune('a'+i)), t0)
	}
}

func (v *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := v.f.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
}

func (v *env) int(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := v.f.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return n
}

func (v *env) str(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := v.f.Pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return s
}

// run sends an asset command for c.
func (v *env) run(t *testing.T, c int64, body *pb.AssetCommand) *pb.AssetCommandResult {
	t.Helper()
	cmd, err := tx.FromProto(tx.ScopeCharacter, c, acct, body, v.clk.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	cmd.NPC = v.npc
	return v.e.Execute(context.Background(), cmd).Result
}

// reply sends an asset command for c and returns the executor's reply
// (Replayed tells a stored result from a new execution).
func (v *env) reply(t *testing.T, c int64, body *pb.AssetCommand) tx.Reply {
	t.Helper()
	cmd, err := tx.FromProto(tx.ScopeCharacter, c, acct, body, v.clk.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	cmd.NPC = v.npc
	return v.e.Execute(context.Background(), cmd)
}

// pin sends QUEST_PIN_SET for c with the quests in order (P2-B13c).
func (v *env) pin(t *testing.T, c int64, req string, questIDs ...string) *pb.AssetCommandResult {
	t.Helper()
	return v.run(t, c, &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_PIN_SET,
		Body: &pb.AssetCommand_QuestPinSet{QuestPinSet: &pb.QuestPinSet{QuestIds: questIDs}}})
}

func (v *env) accept(t *testing.T, c int64, req, questID string) *pb.AssetCommandResult {
	t.Helper()
	return v.run(t, c, &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT,
		Body: &pb.AssetCommand_QuestAccept{QuestAccept: &pb.QuestAccept{QuestId: questID, NpcEntityId: 7}}})
}

func (v *env) abandon(t *testing.T, c int64, req, questID string) *pb.AssetCommandResult {
	t.Helper()
	return v.run(t, c, &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_ABANDON,
		Body: &pb.AssetCommand_QuestAbandon{QuestAbandon: &pb.QuestAbandon{QuestId: questID}}})
}

func (v *env) choose(t *testing.T, c int64, req, dialogue, option string) *pb.AssetCommandResult {
	t.Helper()
	return v.run(t, c, &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE,
		Body: &pb.AssetCommand_DialogueChoose{DialogueChoose: &pb.DialogueChoose{NpcEntityId: 7, DialogueId: dialogue,
			OptionId: option}}})
}

// apply counts ev in its own transaction.
func (v *env) apply(t *testing.T, ev quest.Event) quest.Applied {
	t.Helper()
	var out quest.Applied
	err := pgx.BeginTxFunc(context.Background(), v.f.Pool, pgx.TxOptions{}, func(q pgx.Tx) error {
		var err error
		out, err = quest.Apply(context.Background(), q, ev)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (v *env) kill(t *testing.T, k quest.Kill) quest.Applied {
	t.Helper()
	var out quest.Applied
	err := pgx.BeginTxFunc(context.Background(), v.f.Pool, pgx.TxOptions{}, func(q pgx.Tx) error {
		var err error
		out, err = quest.KillProgress(context.Background(), q, k)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// progress is the stored progress of c's live instance of questID's objective.
func (v *env) progress(t *testing.T, c int64, questID, objective string) int64 {
	t.Helper()
	return v.int(t, `SELECT COALESCE(max(p.progress), -1) FROM quest_objective_progress p
		JOIN quest_instances i USING (quest_instance_id) WHERE i.character_id = $1 AND i.quest_id = $2
		AND p.objective_id = $3 AND i.state IN ('ACTIVE', 'COMPLETABLE', 'REWARDING', 'MIGRATION_REQUIRED')`,
		c, questID, objective)
}

// state is the state of c's latest instance of questID ("" without one).
func (v *env) state(t *testing.T, c int64, questID string) string {
	t.Helper()
	var s string
	err := v.f.Pool.QueryRow(context.Background(), `SELECT state FROM quest_instances WHERE character_id = $1
		AND quest_id = $2 ORDER BY attempt DESC LIMIT 1`, c, questID).Scan(&s)
	if errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// states derives every quest's state for c.
func (v *env) states(t *testing.T, c int64) map[string]quest.State {
	t.Helper()
	st, err := v.rules.States(context.Background(), v.f.Pool, c)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// complete writes a COMPLETED instance of questID for c directly (the
// submit command is P2-B14's).
func (v *env) complete(t *testing.T, c int64, questID string) {
	t.Helper()
	v.exec(t, `INSERT INTO quest_instances (quest_instance_id, character_id, quest_id, quest_type, title_key, state,
		quest_version, objective_version, reward_version, attempt, accept_request_id, accepted_at, completed_at,
		version, updated_at, reward_snapshot)
		VALUES ($1, $2, $3, 'MAIN', 'loc.t', 'COMPLETED', 'v', 'v', 'v', 1, 'r-done', $4, $4, 1, $4, '{}')`,
		int64(v.ids.Next()), c, questID, t0)
}

func ok(t *testing.T, r *pb.AssetCommandResult) {
	t.Helper()
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("result %s %s, want SUCCESS", r.GetResult(), r.GetErrorCode())
	}
}

func refused(t *testing.T, r *pb.AssetCommandResult, code pb.ErrorCode) {
	t.Helper()
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_REJECTED || r.GetErrorCode() != code {
		t.Fatalf("result %s %s, want REJECTED %s", r.GetResult(), r.GetErrorCode(), code)
	}
}

func field(ev telemetry.Event, key string) (telemetry.Field, bool) {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return telemetry.Field{}, false
}

func killEvent(c int64, root, monster string) quest.Event {
	return quest.Event{Character: c, Kind: quest.KindKill, Ref: monster, RootEventID: root, At: t0}
}
