package persist_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B14 schema (README §8.10.14, §8.10.15): one entitlement per source and
// reward key; a consumed entitlement is frozen and never deleted; a pending
// claim moves only DELIVERING → AVAILABLE → CLAIMED, keeps its order per
// character and is never deleted.
func TestRewardSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	ent := func(id int64, key, state string) error {
		return exec(t, f, `INSERT INTO reward_entitlements (entitlement_id, character_id, source_type, source_id,
			reward_key, state, payload, settlement_event_id, created_at, updated_at)
			VALUES ($1, $2, 'QUEST', '900', $3, $4, '{}', 'reward:quest:900', $5, $5)`, id, charA, key, state, s03t0)
	}
	wantOK(t, "entitlement", ent(1, "bundle_a", "CREATED"))
	wantCode(t, "a second entitlement for the same reward", ent(2, "bundle_a", "CREATED"), codeUnique)
	wantCode(t, "unknown state", ent(3, "bundle_b", "LOST"), codeCheck)
	wantCode(t, "consumed without consumed_at", ent(4, "bundle_c", "CONSUMED"), codeCheck)
	wantOK(t, "awaiting system", ent(5, "TITLE:t1", "AWAITING_SYSTEM"))
	wantCode(t, "negative material credit", exec(t, f, `UPDATE reward_entitlements SET material_credit_milli = -1,
		version = version + 1 WHERE entitlement_id = 1`), codeCheck)
	wantCode(t, "key changed", exec(t, f, `UPDATE reward_entitlements SET reward_key = 'bundle_z', version = version + 1
		WHERE entitlement_id = 1`), codeRestrict)
	wantOK(t, "consume", exec(t, f, `UPDATE reward_entitlements SET state = 'CONSUMED', consumed_at = $1,
		consumed_request_id = 'r1', version = version + 1 WHERE entitlement_id = 1`, s03t0))
	wantCode(t, "consumed entitlement changed", exec(t, f, `UPDATE reward_entitlements SET consumed_request_id = 'r2',
		version = version + 1 WHERE entitlement_id = 1`), codeRestrict)
	wantCode(t, "entitlement deleted", exec(t, f, `DELETE FROM reward_entitlements WHERE entitlement_id = 5`), codeRestrict)

	claim := func(id, seq int64, state string) error {
		return exec(t, f, `INSERT INTO pending_claims (pending_claim_id, character_id, entitlement_id, seq, state,
			source_name_key, grants, created_at, updated_at) VALUES ($1, $2, 1, $3, $4, 'loc.q', '[]', $5, $5)`,
			id, charA, seq, state, s03t0)
	}
	wantOK(t, "available claim", claim(10, 1, "AVAILABLE"))
	wantOK(t, "queued claim", claim(11, 2, "DELIVERING"))
	wantCode(t, "the same order twice", claim(12, 2, "DELIVERING"), codeUnique)
	wantCode(t, "unknown claim state", claim(13, 3, "LOST"), codeCheck)
	wantCode(t, "claimed without claimed_at", claim(14, 4, "CLAIMED"), codeCheck)
	wantCode(t, "currency without amount", exec(t, f, `INSERT INTO pending_claims (pending_claim_id, character_id,
		seq, state, source_name_key, grants, currency_id, created_at, updated_at)
		VALUES (15, $1, 5, 'AVAILABLE', 'loc.q', '[]', 'SPIRIT_STONE', $2, $2)`, charA, s03t0), codeCheck)
	wantCode(t, "queued claim claimed directly", exec(t, f, `UPDATE pending_claims SET state = 'CLAIMED',
		claimed_at = $1, claimed_request_id = 'r', version = version + 1 WHERE pending_claim_id = 11`, s03t0), codeRestrict)
	wantOK(t, "queued claim made available", exec(t, f, `UPDATE pending_claims SET state = 'AVAILABLE',
		version = version + 1 WHERE pending_claim_id = 11`))
	wantOK(t, "claim", exec(t, f, `UPDATE pending_claims SET state = 'CLAIMED', claimed_at = $1,
		claimed_request_id = 'r', version = version + 1 WHERE pending_claim_id = 10`, s03t0))
	wantCode(t, "claimed claim changed", exec(t, f, `UPDATE pending_claims SET state = 'AVAILABLE', claimed_at = NULL,
		claimed_request_id = NULL, version = version + 1 WHERE pending_claim_id = 10`), codeRestrict)
	wantCode(t, "claim deleted", exec(t, f, `DELETE FROM pending_claims WHERE pending_claim_id = 11`), codeRestrict)
	wantCode(t, "claim of an unknown entitlement", exec(t, f, `INSERT INTO pending_claims (pending_claim_id,
		character_id, entitlement_id, seq, state, source_name_key, grants, created_at, updated_at)
		VALUES (16, $1, 999, 6, 'AVAILABLE', 'loc.q', '[]', $2, $2)`, charA, s03t0), codeForeignKey)
}

// P2-B14 (总指挥 2026-12-15, option b): every quest instance row (ACTIVE
// and later; earlier states never have a row) carries the reward snapshot
// frozen at accept, a JSON object that never changes.
func TestQuestRewardSnapshotConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	inst := func(id int64, quest, snapshot string) error {
		return exec(t, f, `INSERT INTO quest_instances (quest_instance_id, character_id, quest_id, quest_type, title_key,
			state, quest_version, objective_version, reward_version, reward_bundle_id, attempt, accept_request_id,
			accepted_at, version, updated_at, reward_snapshot)
			VALUES ($1, $2, $3, 'MAIN', 'loc.t', 'ACTIVE', 'v@1', 'o@1', 'rb@1', 'rb', 1, 'r', $4, 1, $4, $5::jsonb)`,
			id, charA, quest, s03t0, snapshot)
	}
	wantCode(t, "active instance without a snapshot", exec(t, f, `INSERT INTO quest_instances (quest_instance_id,
		character_id, quest_id, quest_type, title_key, state, quest_version, objective_version, reward_version, attempt,
		accept_request_id, accepted_at, version, updated_at)
		VALUES (1, $1, 'mq1', 'MAIN', 'loc.t', 'ACTIVE', 'v@1', 'o@1', 'none', 1, 'r', $2, 1, $2)`, charA, s03t0),
		codeCheck)
	wantCode(t, "snapshot not an object", inst(2, "mq2", `[]`), codeCheck)
	wantOK(t, "active instance with its snapshot", inst(3, "mq3", `{"id":"rb","cultivation":10}`))
	wantCode(t, "snapshot cleared on completion", exec(t, f, `UPDATE quest_instances SET state = 'COMPLETABLE',
		reward_snapshot = NULL, version = 2 WHERE quest_instance_id = 3`), codeRestrict)
	wantCode(t, "snapshot changed", exec(t, f, `UPDATE quest_instances SET reward_snapshot = '{"id":"rb"}',
		version = 2 WHERE quest_instance_id = 3`), codeRestrict)
	wantOK(t, "completable keeps the snapshot", exec(t, f, `UPDATE quest_instances SET state = 'COMPLETABLE',
		completable_at = $1, version = 2 WHERE quest_instance_id = 3`, s03t0))
}
