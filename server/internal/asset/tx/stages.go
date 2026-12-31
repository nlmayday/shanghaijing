package tx

import "time"

// Stages are the durations of one command's business transaction
// (总指挥 2026-12-31, asset command latency), read off Deps.Clock. A stage
// the command did not reach has its Has flag false and a zero duration;
// replays, refusals stored without the business transaction and invalid
// commands report no stage.
//
//   - Begin: Store.Begin (taking a pool connection and BEGIN).
//   - Lock: the business locks, from before the first Tx.Lock to after the
//     last (one SELECT … FOR UPDATE / FOR NO KEY UPDATE per key, in the
//     global order), waiting for other holders included; up to the failing
//     lock when one fails.
//   - DB: after the locks until before COMMIT: the handler (its
//     statements; rows a handler statement locks by itself count here),
//     building and writing the result row. When the handler refuses or
//     fails, until it returns (the rollback is not counted).
//   - Commit: Tx.Commit.
type Stages struct {
	Begin, Lock, DB, Commit             time.Duration
	HasBegin, HasLock, HasDB, HasCommit bool
}
