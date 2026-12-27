// Package questdb is the SQL of quests (P2-B13): quest_instances (00040),
// quest_objective_progress and quest_progress_events (00041), the manual
// pin order quest_pins (00047, P2-B13c). The state
// machine, the objective matching and the events live in domain/quest;
// this package only reads and writes, inside a transaction its caller owns
// (or on a pool for the plain reads).
package questdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is a transaction (or a pool for the plain reads).
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// ErrLive: the character already has an in-progress instance of the quest
// (quest_instances_live_uq).
var ErrLive = errors.New("questdb: quest already in progress")

// ErrStale: the instance was not in the expected state.
var ErrStale = errors.New("questdb: instance state changed")

const (
	sqlUniqueViolation = "23505"
	liveConstraint     = "quest_instances_live_uq"
)

// LiveStates are the states of an in-progress instance (the live index).
var LiveStates = []string{"ACTIVE", "COMPLETABLE", "REWARDING", "MIGRATION_REQUIRED"}

// Instance is one quest_instances row.
type Instance struct {
	ID               int64
	Character        int64
	QuestID          string
	QuestType        string
	TitleKey         string
	State            string
	QuestVersion     string
	ObjectiveVersion string
	RewardVersion    string
	RewardBundleID   string // "" for none
	// RewardSnapshot is the reward bundle's generation inputs frozen at
	// accept (a JSON object; "{}" for none or for rows older than it).
	RewardSnapshot  []byte
	Attempt         int
	AcceptRequestID string
	AcceptedAt      time.Time
	CompletableAt   time.Time // zero until COMPLETABLE
	Version         int64
}

// Objective is one quest_objective_progress row.
type Objective struct {
	InstanceID int64
	ID         string
	EventType  string
	Spec       []byte // JSON object
	Order      int
	DescKey    string
	Progress   int64
	Target     int64
	Choice     string // "" until a choice was committed
}

// Done reports whether the objective reached its target.
func (o Objective) Done() bool { return o.Progress >= o.Target }

// InsertInstance writes a new ACTIVE instance; ErrLive when the character
// already has one of the quest in progress.
func InsertInstance(ctx context.Context, q Querier, in Instance, now time.Time) error {
	var bundle any
	if in.RewardBundleID != "" {
		bundle = in.RewardBundleID
	}
	_, err := q.Exec(ctx, `INSERT INTO quest_instances (quest_instance_id, character_id, quest_id, quest_type, title_key,
		state, quest_version, objective_version, reward_version, reward_bundle_id, attempt, accept_request_id,
		accepted_at, version, updated_at, reward_snapshot)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 1, $13, $14::jsonb)`,
		in.ID, in.Character, in.QuestID, in.QuestType, in.TitleKey, in.State, in.QuestVersion, in.ObjectiveVersion,
		in.RewardVersion, bundle, in.Attempt, in.AcceptRequestID, now, snapshotArg(in.RewardSnapshot))
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == sqlUniqueViolation && pe.ConstraintName == liveConstraint {
		return ErrLive
	}
	if err != nil {
		return fmt.Errorf("questdb: insert instance %s of %d: %w", in.QuestID, in.Character, err)
	}
	return nil
}

// snapshotArg is the reward snapshot as a query argument (NULL when
// absent, which the schema refuses).
func snapshotArg(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}

// InsertObjective writes one objective row of a new instance.
func InsertObjective(ctx context.Context, q Querier, o Objective, now time.Time) error {
	if _, err := q.Exec(ctx, `INSERT INTO quest_objective_progress (quest_instance_id, objective_id, event_type, spec,
		sort_order, desc_key, progress, target, updated_at) VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8)`,
		o.InstanceID, o.ID, o.EventType, o.Spec, o.Order, o.DescKey, o.Target, now); err != nil {
		return fmt.Errorf("questdb: insert objective %s of %d: %w", o.ID, o.InstanceID, err)
	}
	return nil
}

// NextAttempt is the attempt number of the character's next instance of
// the quest (1 for the first).
func NextAttempt(ctx context.Context, q Querier, character int64, questID string) (int, error) {
	var n int
	if err := q.QueryRow(ctx, `SELECT COALESCE(max(attempt), 0) + 1 FROM quest_instances
		WHERE character_id = $1 AND quest_id = $2`, character, questID).Scan(&n); err != nil {
		return 0, fmt.Errorf("questdb: attempts of %s for %d: %w", questID, character, err)
	}
	return n, nil
}

const selectInstance = `SELECT quest_instance_id, character_id, quest_id, quest_type, title_key, state, quest_version,
	objective_version, reward_version, COALESCE(reward_bundle_id, ''), attempt, accept_request_id, accepted_at,
	completable_at, version, reward_snapshot FROM quest_instances`

func scanInstance(r pgx.Row) (Instance, error) {
	var in Instance
	var completable *time.Time
	if err := r.Scan(&in.ID, &in.Character, &in.QuestID, &in.QuestType, &in.TitleKey, &in.State, &in.QuestVersion,
		&in.ObjectiveVersion, &in.RewardVersion, &in.RewardBundleID, &in.Attempt, &in.AcceptRequestID, &in.AcceptedAt,
		&completable, &in.Version, &in.RewardSnapshot); err != nil {
		return Instance{}, err
	}
	if completable != nil {
		in.CompletableAt = *completable
	}
	return in, nil
}

// Live reads the character's in-progress instances in acceptance order;
// lock takes their row locks for the transaction.
func Live(ctx context.Context, q Querier, character int64, lock bool) ([]Instance, error) {
	sql := selectInstance + ` WHERE character_id = $1 AND state = ANY($2) ORDER BY accepted_at, quest_instance_id`
	if lock {
		sql += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, sql, character, LiveStates)
	if err != nil {
		return nil, fmt.Errorf("questdb: live instances of %d: %w", character, err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Instance, error) { return scanInstance(r) })
	if err != nil {
		return nil, fmt.Errorf("questdb: live instances of %d: %w", character, err)
	}
	return out, nil
}

// Completed lists the quests the character has a COMPLETED instance of.
func Completed(ctx context.Context, q Querier, character int64) (map[string]bool, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT quest_id FROM quest_instances WHERE character_id = $1
		AND state = 'COMPLETED'`, character)
	if err != nil {
		return nil, fmt.Errorf("questdb: completed quests of %d: %w", character, err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("questdb: completed quests of %d: %w", character, err)
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// Objectives reads the objectives of the instances, by instance, in
// display order; lock takes their row locks.
func Objectives(ctx context.Context, q Querier, instances []int64, lock bool) (map[int64][]Objective, error) {
	sql := `SELECT quest_instance_id, objective_id, event_type, spec, sort_order, desc_key, progress, target,
		COALESCE(choice_option_id, '') FROM quest_objective_progress WHERE quest_instance_id = ANY($1)
		ORDER BY quest_instance_id, sort_order, objective_id`
	if lock {
		sql += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, sql, instances)
	if err != nil {
		return nil, fmt.Errorf("questdb: objectives: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Objective, error) {
		var o Objective
		err := r.Scan(&o.InstanceID, &o.ID, &o.EventType, &o.Spec, &o.Order, &o.DescKey, &o.Progress, &o.Target, &o.Choice)
		return o, err
	})
	if err != nil {
		return nil, fmt.Errorf("questdb: objectives: %w", err)
	}
	out := make(map[int64][]Objective, len(instances))
	for _, o := range list {
		out[o.InstanceID] = append(out[o.InstanceID], o)
	}
	return out, nil
}

// Count is one counted progress step.
type Count struct {
	RootEventID string
	InstanceID  int64
	ObjectiveID string
	Delta       int64
	Before      int64
	Choice      string // CHOICE objectives: the committed option
	RequestID   string
}

// Record writes the step's event row and moves the objective's progress,
// unless the root event was already counted for this objective of this
// instance (counted false, nothing written).
func Record(ctx context.Context, q Querier, c Count, now time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `INSERT INTO quest_progress_events (root_event_id, objective_id, quest_instance_id, delta,
		progress_before, progress_after, request_id, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT DO NOTHING`, c.RootEventID, c.ObjectiveID, c.InstanceID, c.Delta, c.Before, c.Before+c.Delta,
		c.RequestID, now)
	if err != nil {
		return false, fmt.Errorf("questdb: count %s on %d/%s: %w", c.RootEventID, c.InstanceID, c.ObjectiveID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	var choice any
	if c.Choice != "" {
		choice = c.Choice
	}
	tag, err = q.Exec(ctx, `UPDATE quest_objective_progress SET progress = $3, version = version + 1,
		choice_option_id = COALESCE($4, choice_option_id), updated_at = $5
		WHERE quest_instance_id = $1 AND objective_id = $2 AND progress = $6`,
		c.InstanceID, c.ObjectiveID, c.Before+c.Delta, choice, now, c.Before)
	if err != nil {
		return false, fmt.Errorf("questdb: progress %d/%s: %w", c.InstanceID, c.ObjectiveID, err)
	}
	if tag.RowsAffected() != 1 {
		return false, fmt.Errorf("%w: objective %d/%s not at %d", ErrStale, c.InstanceID, c.ObjectiveID, c.Before)
	}
	return true, nil
}

// SetState moves an instance from one state to another, raising its
// version; ErrStale when it is not in from. Times: completable_at when to
// is COMPLETABLE, completed_at for COMPLETED, closed_at for the closing
// states.
func SetState(ctx context.Context, q Querier, id int64, from, to string, now time.Time) (int64, error) {
	var v int64
	err := q.QueryRow(ctx, `UPDATE quest_instances SET state = $3, version = version + 1, updated_at = $4,
		completable_at = CASE WHEN $3 = 'COMPLETABLE' THEN $4 ELSE completable_at END,
		completed_at = CASE WHEN $3 = 'COMPLETED' THEN $4 ELSE completed_at END,
		closed_at = CASE WHEN $3 IN ('ABANDONED', 'FAILED', 'TERMINATED', 'CLOSED_COMPENSATED')
			THEN COALESCE(closed_at, $4) ELSE NULL END
		WHERE quest_instance_id = $1 AND state = $2 RETURNING version`, id, from, to, now).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("%w: instance %d not %s", ErrStale, id, from)
	}
	if err != nil {
		return 0, fmt.Errorf("questdb: instance %d %s → %s: %w", id, from, to, err)
	}
	return v, nil
}

// Touch raises an instance's version (a counted objective step).
func Touch(ctx context.Context, q Querier, id int64, now time.Time) error {
	if _, err := q.Exec(ctx, `UPDATE quest_instances SET version = version + 1, updated_at = $2
		WHERE quest_instance_id = $1`, id, now); err != nil {
		return fmt.Errorf("questdb: touch instance %d: %w", id, err)
	}
	return nil
}

// LogVersion is the character's quest log version: the sum of every
// instance's version plus the pin order's (quest_pins, P2-B13c). Rows are
// never deleted and versions only rise, so any committed change raises it.
func LogVersion(ctx context.Context, q Querier, character int64) (int64, error) {
	var v int64
	if err := q.QueryRow(ctx, `SELECT COALESCE((SELECT sum(version) FROM quest_instances WHERE character_id = $1), 0)
		+ COALESCE((SELECT version FROM quest_pins WHERE character_id = $1), 0)`, character).Scan(&v); err != nil {
		return 0, fmt.Errorf("questdb: log version of %d: %w", character, err)
	}
	return v, nil
}

// Discovered returns the root events of the character's permanent
// discoveries of the landmarks (landmark_discoveries), by landmark.
func Discovered(ctx context.Context, q Querier, character int64, landmarks []string) (map[string]string, error) {
	out := map[string]string{}
	if len(landmarks) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `SELECT landmark_id, root_event_id FROM landmark_discoveries
		WHERE character_id = $1 AND landmark_id = ANY($2)`, character, landmarks)
	if err != nil {
		return nil, fmt.Errorf("questdb: discoveries of %d: %w", character, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, root string
		if err := rows.Scan(&id, &root); err != nil {
			return nil, fmt.Errorf("questdb: discoveries of %d: %w", character, err)
		}
		out[id] = root
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("questdb: discoveries of %d: %w", character, err)
	}
	return out, nil
}

// Owner is the character's account and the account's test mark.
func Owner(ctx context.Context, q Querier, character int64) (int64, bool, error) {
	var acct int64
	var test bool
	err := q.QueryRow(ctx, `SELECT c.account_id, a.is_test FROM characters c JOIN accounts a USING (account_id)
		WHERE c.character_id = $1`, character).Scan(&acct, &test)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("questdb: owner of %d: %w", character, err)
	}
	return acct, test, nil
}

// ClassOf is the character's class (characters.class_id; "" without the
// character): the faction a faction-view screen shows (P2-B19).
func ClassOf(ctx context.Context, q Querier, character int64) (string, error) {
	var class string
	err := q.QueryRow(ctx, `SELECT class_id FROM characters WHERE character_id = $1`, character).Scan(&class)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("questdb: class of %d: %w", character, err)
	}
	return class, nil
}

// Pins reads the character's manual pin order (quest instance IDs,
// quest_pins 00047, P2-B13c; empty without a row). lock takes the row lock.
func Pins(ctx context.Context, q Querier, character int64, lock bool) ([]int64, error) {
	sql := `SELECT quest_instance_ids FROM quest_pins WHERE character_id = $1`
	if lock {
		sql += ` FOR UPDATE`
	}
	var ids []int64
	err := q.QueryRow(ctx, sql, character).Scan(&ids)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("questdb: pins of %d: %w", character, err)
	}
	return ids, nil
}

// SetPins replaces the character's manual pin order; the row's version
// rises on every write.
func SetPins(ctx context.Context, q Querier, character int64, ids []int64, now time.Time) error {
	if ids == nil {
		ids = []int64{}
	}
	if _, err := q.Exec(ctx, `INSERT INTO quest_pins (character_id, quest_instance_ids, version, updated_at)
		VALUES ($1, $2, 1, $3) ON CONFLICT (character_id) DO UPDATE SET
		quest_instance_ids = EXCLUDED.quest_instance_ids, version = quest_pins.version + 1,
		updated_at = EXCLUDED.updated_at`, character, ids, now); err != nil {
		return fmt.Errorf("questdb: set pins of %d: %w", character, err)
	}
	return nil
}
