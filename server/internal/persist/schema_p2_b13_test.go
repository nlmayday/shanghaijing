package persist_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B13 schema (00040, 00041): one live instance per quest and
// character; closed instances and frozen columns never change; progress
// never falls nor passes its target; one root event counts once per
// objective; the progress record is append-only.
func TestQuestSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	inst := func(id int64, attempt int, state string) error {
		done := "NULL"
		if state == "COMPLETED" {
			done = "$5"
		}
		return exec(t, f, `INSERT INTO quest_instances (quest_instance_id, character_id, quest_id, quest_type, title_key,
			state, quest_version, objective_version, reward_version, attempt, accept_request_id, accepted_at,
			completed_at, version, updated_at, reward_snapshot)
			VALUES ($1, $2, 'mq101', 'MAIN', 'loc.t', $3, 'mq101@1', 'o@1', 'none', $4, 'r', $5, `+done+`, 1, $5, '{}')`,
			id, charA, state, attempt, s03t0)
	}
	wantOK(t, "active instance", inst(1, 1, "ACTIVE"))
	wantCode(t, "a second live instance", inst(2, 2, "COMPLETABLE"), codeUnique)
	wantCode(t, "the same attempt twice", inst(3, 1, "COMPLETED"), codeUnique)
	wantCode(t, "completed without completed_at", exec(t, f, `UPDATE quest_instances SET state = 'COMPLETED',
		version = 2 WHERE quest_instance_id = 1`), codeCheck)
	wantCode(t, "frozen version changed", exec(t, f, `UPDATE quest_instances SET quest_version = 'mq101@2',
		version = 2 WHERE quest_instance_id = 1`), codeRestrict)
	wantCode(t, "version not raised", exec(t, f, `UPDATE quest_instances SET state = 'COMPLETABLE'
		WHERE quest_instance_id = 1`), codeRestrict)
	wantCode(t, "instance deleted", exec(t, f, `DELETE FROM quest_instances WHERE quest_instance_id = 1`), codeRestrict)

	obj := func(event, choice string) error {
		return exec(t, f, `INSERT INTO quest_objective_progress (quest_instance_id, objective_id, event_type, spec,
			sort_order, desc_key, progress, target, choice_option_id, version, updated_at)
			VALUES (1, $1, $2, '{}', 1, 'loc.o', 0, 3, NULLIF($3, ''), 0, $4)`, "o_"+event, event, choice, s03t0)
	}
	wantCode(t, "unknown objective type", obj("DANCE", ""), codeCheck)
	wantCode(t, "a choice on a kill objective", obj("KILL", "go"), codeCheck)
	wantOK(t, "kill objective", obj("KILL", ""))
	wantCode(t, "progress past the target", exec(t, f, `UPDATE quest_objective_progress SET progress = 4, version = 1
		WHERE objective_id = 'o_KILL'`), codeCheck)
	wantOK(t, "progress", exec(t, f, `UPDATE quest_objective_progress SET progress = 2, version = 1
		WHERE objective_id = 'o_KILL'`))
	wantCode(t, "progress falling", exec(t, f, `UPDATE quest_objective_progress SET progress = 1, version = 2
		WHERE objective_id = 'o_KILL'`), codeRestrict)
	wantCode(t, "frozen target changed", exec(t, f, `UPDATE quest_objective_progress SET target = 5, version = 2
		WHERE objective_id = 'o_KILL'`), codeRestrict)

	rec := func(root string, before, delta, after int64) error {
		return exec(t, f, `INSERT INTO quest_progress_events (root_event_id, objective_id, quest_instance_id, delta,
			progress_before, progress_after, request_id, created_at) VALUES ($1, 'o_KILL', 1, $2, $3, $4, $1, $5)`,
			root, delta, before, after, s03t0)
	}
	wantCode(t, "counts that do not add up", rec("drop:1", 0, 1, 2), codeCheck)
	wantOK(t, "first count", rec("drop:1", 0, 1, 1))
	wantCode(t, "the same root twice", rec("drop:1", 1, 1, 2), codeUnique)
	wantCode(t, "progress record rewritten", exec(t, f, `UPDATE quest_progress_events SET delta = 2`), codeRestrict)
	wantCode(t, "progress record deleted", exec(t, f, `DELETE FROM quest_progress_events`), codeRestrict)
}
