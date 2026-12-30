package tx

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Errors of the executor and its store.
var (
	// ErrInvalid is a malformed command; it is refused without a result row.
	ErrInvalid = errors.New("tx: invalid command")
	// ErrDuplicate is a result row already stored under the same key.
	ErrDuplicate = errors.New("tx: result already stored for this request")
	// ErrLockTimeout is a business lock wait that ran out (§2: nothing changed).
	ErrLockTimeout = errors.New("tx: lock wait timed out")
	// ErrInvariant is an invariant check failure: the path freezes with
	// FAILED_FINAL ASSET_INVARIANT_FROZEN for manual handling (§17). Handlers
	// wrap it.
	ErrInvariant = errors.New("tx: invariant check failed")
)

// Querier is what a handler runs statements with inside the command's
// transaction; persist/itemdb.New and persist/walletdb.WithTx accept it.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Tx is one open database transaction of one asset command.
type Tx interface {
	Querier
	// Lock takes one business lock; a wait that runs out is ErrLockTimeout.
	Lock(ctx context.Context, k LockKey) error
	// SaveResult writes the result row; an existing row is ErrDuplicate.
	SaveResult(ctx context.Context, r Record) error
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// Store is the executor's database: transactions and the result tables.
type Store interface {
	Begin(ctx context.Context) (Tx, error)
	// Lookup reads a stored result.
	Lookup(ctx context.Context, k Key) (Record, bool, error)
	// SaveFinal stores a REJECTED or FAILED_FINAL result in a transaction of
	// its own, after the business transaction was rolled back (persist
	// README §8.4); an existing row is ErrDuplicate.
	SaveFinal(ctx context.Context, r Record) error
}

// SubKeyLookup is a Store that lists the per-sub-key results of one
// request (ISS-409: a result query by request_id alone for pickups).
type SubKeyLookup interface {
	// LookupSubKeys reads every stored result of k's initiator and
	// request_id whose sub key is not empty; k.SubKey is ignored.
	LookupSubKeys(ctx context.Context, k Key) ([]Record, error)
}

// Record is one stored result row.
type Record struct {
	Key
	Operation   string // AssetOperation name without its prefix
	RequestHash string
	Status      Status
	ErrorCode   string // ErrorCode name without its prefix; empty for SUCCESS
	Result      []byte // serialized AssetCommandResult, returned as is on replay
	RootEventID string // empty unless SUCCESS
	ConfigHash  string
	AcceptedAt  time.Time
	CommittedAt time.Time
	RetainUntil time.Time // absolute retention deadline
}
