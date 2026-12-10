// Package persisttest is the integration-test fixture of README §3: a
// temporary PostgreSQL schema with every migration applied and a Redis key
// prefix, both removed by t.Cleanup even when the test fails. Without the
// test connection variables the tests that use it are skipped with the
// reason, unless SHJ_TEST_REQUIRE_STORES=1 makes that a failure.
package persisttest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
)

// Timeout bounds the fixture's own database work (README §3).
const Timeout = 30 * time.Second

const (
	schemaPrefix = "t_"
	keyPrefix    = "t:"
	createdKey   = "__created"
	createdNote  = "created_unix="
)

// TB is the part of testing.TB the fixture uses.
type TB interface {
	Helper()
	Cleanup(func())
	Skipf(format string, args ...any)
	Fatalf(format string, args ...any)
	Logf(format string, args ...any)
}

// Fixture is one test's private schema and key prefix.
type Fixture struct {
	Pool   *pgxpool.Pool // search_path = Schema
	Redis  *redis.Client // test database 1
	Schema string        // t_<12 hex>
	Prefix string        // t:<same hex>:
}

// Key joins parts under the fixture's prefix; all test keys go through it.
func (f *Fixture) Key(parts ...string) string { return f.Prefix + strings.Join(parts, ":") }

func urls(t TB) (string, string) {
	t.Helper()
	db, rd := os.Getenv(persist.EnvTestDatabaseURL), os.Getenv(persist.EnvTestRedisURL)
	if db == "" || rd == "" {
		var missing []string
		if db == "" {
			missing = append(missing, persist.EnvTestDatabaseURL)
		}
		if rd == "" {
			missing = append(missing, persist.EnvTestRedisURL)
		}
		if os.Getenv(persist.EnvRequireStores) == "1" {
			t.Fatalf("persisttest: %s not set and %s=1", strings.Join(missing, ", "), persist.EnvRequireStores)
		}
		t.Skipf("persisttest: skipped, %s not set (make test-offline)", strings.Join(missing, ", "))
	}
	return db, rd
}

// New creates the fixture: schema, every migration, pool and Redis prefix.
func New(t TB) *Fixture {
	t.Helper()
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatalf("persisttest: %v", err)
	}
	return NewWithMigrations(t, migs)
}

// NewWithMigrations is New with only the given migrations applied, for
// tests that start from an older database and migrate it forward.
func NewWithMigrations(t TB, migs []persist.Migration) *Fixture {
	t.Helper()
	dbURL, redisURL := urls(t)
	id := randomID(t)
	f := &Fixture{Schema: schemaPrefix + id, Prefix: keyPrefix + id + ":"}
	// The slot wait is outside the fixture's Timeout.
	release, err := processSlots.acquire(holderName(t, id), slotWait)
	if err != nil {
		t.Fatalf("persisttest: %v", err)
	}
	t.Cleanup(release)
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	// One pool does everything, the schema's creation and drop included
	// (search_path may name a schema that does not exist yet).
	if f.Pool, err = openPool(ctx, dbURL, f.Schema); err != nil {
		t.Fatalf("persisttest: %v", err)
	}
	t.Cleanup(f.Pool.Close)
	if _, err := f.Pool.Exec(ctx, fmt.Sprintf("CREATE SCHEMA %s; COMMENT ON SCHEMA %s IS '%s%d'",
		f.Schema, f.Schema, createdNote, time.Now().Unix())); err != nil {
		t.Fatalf("persisttest: create schema: %v", err)
	}
	t.Cleanup(func() { dropSchema(t, f.Pool, f.Schema) })
	if _, err := persist.Migrate(ctx, f.Pool, migs); err != nil {
		t.Fatalf("persisttest: %v", err)
	}
	if f.Redis, err = persist.OpenRedis(ctx, redisURL); err != nil {
		t.Fatalf("persisttest: %v", err)
	}
	t.Cleanup(func() { _ = f.Redis.Close() })
	if err := f.Redis.Set(ctx, f.Key(createdKey), time.Now().Unix(), 0).Err(); err != nil {
		t.Fatalf("persisttest: redis marker: %v", err)
	}
	t.Cleanup(func() { deletePrefix(t, f.Redis, f.Prefix) })
	return f
}

// holderName keys the test's slot: the test name when t has one (so a test
// with several fixtures takes one slot), else the fixture's own id.
func holderName(t TB, id string) string {
	if n, ok := t.(interface{ Name() string }); ok {
		return n.Name()
	}
	return id
}

// openPool opens a pool of at most poolMaxConns connections on searchPath,
// tagged with it as application_name (pg_stat_activity shows whose it is).
func openPool(ctx context.Context, dbURL, searchPath string) (*pgxpool.Pool, error) {
	u, err := url.Parse(dbURL)
	if err != nil {
		return nil, fmt.Errorf("persisttest: bad %s: %s", persist.EnvTestDatabaseURL, persist.Redact(dbURL))
	}
	q := u.Query()
	q.Set("pool_max_conns", strconv.Itoa(poolMaxConns))
	if searchPath != "" {
		q.Set("application_name", searchPath)
	}
	u.RawQuery = q.Encode()
	return persist.OpenPostgres(ctx, u.String(), searchPath)
}

func randomID(t TB) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("persisttest: random id: %v", err)
	}
	return hex.EncodeToString(b)
}

func dropSchema(t TB, admin *pgxpool.Pool, schema string) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	if _, err := admin.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
		t.Logf("persisttest: drop schema %s: %v", schema, err)
	}
}

func deletePrefix(t TB, rdb *redis.Client, prefix string) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	if _, err := deleteKeys(ctx, rdb, prefix); err != nil {
		t.Logf("persisttest: delete %s*: %v", prefix, err)
	}
}

// deleteKeys removes every key under prefix with SCAN (never KEYS).
func deleteKeys(ctx context.Context, rdb *redis.Client, prefix string) (int, error) {
	n := 0
	it := rdb.Scan(ctx, 0, prefix+"*", 200).Iterator()
	for key := range it.Vals(ctx) {
		if err := rdb.Del(ctx, key).Err(); err != nil {
			return n, err
		}
		n++
	}
	return n, it.Err()
}

// Sweep removes leftover t_ schemas and t: prefixes created before
// now − olderThan (README §3). match, when not nil, limits the sweep to the
// schema names and key prefixes it accepts. It returns the dropped schemas
// and the number of deleted keys.
func Sweep(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, olderThan time.Duration, now time.Time, match func(string) bool) ([]string, int, error) {
	if match == nil {
		match = func(string) bool { return true }
	}
	cutoff := now.Add(-olderThan).Unix()
	schemas, err := staleSchemas(ctx, pool, cutoff)
	if err != nil {
		return nil, 0, err
	}
	var dropped []string
	for _, s := range schemas {
		if !match(s) {
			continue
		}
		if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+s+" CASCADE"); err != nil {
			return dropped, 0, fmt.Errorf("persisttest: sweep %s: %w", s, err)
		}
		dropped = append(dropped, s)
	}
	keys, err := sweepKeys(ctx, rdb, cutoff, match)
	return dropped, keys, err
}

func staleSchemas(ctx context.Context, pool *pgxpool.Pool, cutoff int64) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT nspname, coalesce(obj_description(oid, 'pg_namespace'), '')
		FROM pg_namespace WHERE nspname LIKE 't\_%'`)
	if err != nil {
		return nil, fmt.Errorf("persisttest: list schemas: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name, note string
		if err := rows.Scan(&name, &note); err != nil {
			return nil, err
		}
		ts, err := strconv.ParseInt(strings.TrimPrefix(note, createdNote), 10, 64)
		if err != nil || ts <= cutoff {
			out = append(out, name)
		}
	}
	return out, rows.Err()
}

func sweepKeys(ctx context.Context, rdb *redis.Client, cutoff int64, match func(string) bool) (int, error) {
	total := 0
	it := rdb.Scan(ctx, 0, keyPrefix+"*:"+createdKey, 200).Iterator()
	for marker := range it.Vals(ctx) {
		prefix := strings.TrimSuffix(marker, createdKey)
		if !match(prefix) {
			continue
		}
		ts, err := rdb.Get(ctx, marker).Int64()
		if err != nil || ts > cutoff {
			continue
		}
		n, err := deleteKeys(ctx, rdb, prefix)
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, it.Err()
}
