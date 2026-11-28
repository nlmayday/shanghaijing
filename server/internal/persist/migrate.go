// Package persist holds the PostgreSQL and Redis connections and the
// migration executor (server/internal/persist/README.md). Connection
// settings come only from environment variables; migrations are embedded in
// the binary and run forward only, one transaction each, under an advisory
// lock, with their content hash recorded in schema_migrations.
package persist

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var embedded embed.FS

// ErrBadMigration marks a migration set that breaks the numbering rules.
var ErrBadMigration = errors.New("persist: bad migration set")

// ErrChangedMigration marks an applied migration whose content changed.
var ErrChangedMigration = errors.New("persist: applied migration changed")

var migrationName = regexp.MustCompile(`^([0-9]{5})_[a-z0-9_]+\.sql$`)

// Migration is one forward-only migration file.
type Migration struct {
	Version int
	Name    string
	SQL     string
	SHA256  string // hex SHA-256 of the file content
}

// Embedded returns the migrations compiled into the binary.
func Embedded() ([]Migration, error) {
	sub, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, fmt.Errorf("persist: embedded migrations: %w", err)
	}
	return LoadMigrations(sub)
}

// LoadMigrations reads the .sql files at the root of fsys and checks the
// rules of README §1: five-digit numbers from 00001, consecutive, unique,
// lower-case names, non-empty bodies.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("persist: read migrations: %w", err)
	}
	var out []Migration
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("%w: file name %q", ErrBadMigration, e.Name())
		}
		body, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("persist: read %s: %w", e.Name(), err)
		}
		if strings.TrimSpace(string(body)) == "" {
			return nil, fmt.Errorf("%w: %s is empty", ErrBadMigration, e.Name())
		}
		v, _ := strconv.Atoi(m[1])
		sum := sha256.Sum256(body)
		out = append(out, Migration{Version: v, Name: e.Name(), SQL: string(body), SHA256: hex.EncodeToString(sum[:])})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Version < out[j].Version || (out[i].Version == out[j].Version && out[i].Name < out[j].Name)
	})
	for i, m := range out {
		if m.Version != i+1 {
			return nil, fmt.Errorf("%w: expected %05d, found %s", ErrBadMigration, i+1, m.Name)
		}
	}
	return out, nil
}

// Migrate applies the migrations not yet recorded in the current schema
// (search_path) and returns how many it applied. It holds an advisory lock
// keyed by the schema, checks recorded hashes and refuses changed files.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migs []Migration) (int, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("persist: migrate: acquire: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtext(current_schema()))"); err != nil {
		return 0, fmt.Errorf("persist: migrate: lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtext(current_schema()))")
	}()
	done, err := appliedMigrations(ctx, conn.Conn())
	if err != nil {
		return 0, err
	}
	applied := 0
	for _, m := range migs {
		if sum, ok := done[m.Version]; ok {
			if sum != m.SHA256 {
				return applied, fmt.Errorf("%w: %s", ErrChangedMigration, m.Name)
			}
			continue
		}
		if err := applyOne(ctx, conn.Conn(), m); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

func appliedMigrations(ctx context.Context, conn *pgx.Conn) (map[int]string, error) {
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT to_regclass('schema_migrations') IS NOT NULL").Scan(&exists); err != nil {
		return nil, fmt.Errorf("persist: migrate: probe: %w", err)
	}
	out := map[int]string{}
	if !exists {
		return out, nil
	}
	rows, err := conn.Query(ctx, "SELECT version, sha256 FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("persist: migrate: read records: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		var sum string
		if err := rows.Scan(&v, &sum); err != nil {
			return nil, fmt.Errorf("persist: migrate: scan record: %w", err)
		}
		out[v] = sum
	}
	return out, rows.Err()
}

func applyOne(ctx context.Context, conn *pgx.Conn, m Migration) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("persist: migrate %s: begin: %w", m.Name, err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, m.SQL); err != nil {
		return fmt.Errorf("persist: migrate %s: %w", m.Name, err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version, name, sha256) VALUES ($1, $2, $3)",
		m.Version, m.Name, m.SHA256); err != nil {
		return fmt.Errorf("persist: migrate %s: record: %w", m.Name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("persist: migrate %s: commit: %w", m.Name, err)
	}
	return nil
}
