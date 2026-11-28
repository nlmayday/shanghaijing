package persist

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// The embedded migrations are numbered 00001.. without gaps or duplicates
// and P0 only has the framework's own metadata table.
func TestEmbeddedMigrationsAreWellFormed(t *testing.T) {
	migs, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(migs) == 0 || migs[0].Version != 1 || migs[0].Name != "00001_migration_meta.sql" {
		t.Fatalf("migrations %+v", migs)
	}
	for i, m := range migs {
		if m.Version != i+1 || len(m.SHA256) != 64 || strings.TrimSpace(m.SQL) == "" {
			t.Errorf("migration %d: %+v", i, m)
		}
	}
	if !strings.Contains(migs[0].SQL, "schema_migrations") {
		t.Error("00001 must create schema_migrations")
	}
}

// The checker rejects duplicate or missing numbers and bad names.
func TestMigrationNumberingChecks(t *testing.T) {
	sql := &fstest.MapFile{Data: []byte("SELECT 1;")}
	cases := map[string]fstest.MapFS{
		"duplicate number": {"00001_a.sql": sql, "00001_b.sql": sql},
		"gap":              {"00001_a.sql": sql, "00003_c.sql": sql},
		"not from 00001":   {"00002_b.sql": sql},
		"bad name":         {"00001_A-B.sql": sql},
		"short number":     {"0001_a.sql": sql},
		"empty file":       {"00001_a.sql": &fstest.MapFile{Data: []byte("  ")}},
	}
	for name, fsys := range cases {
		if _, err := LoadMigrations(fsys); !errors.Is(err, ErrBadMigration) {
			t.Errorf("%s: got %v, want ErrBadMigration", name, err)
		}
	}
	good := fstest.MapFS{"00001_a.sql": sql, "00002_b_c.sql": sql, "README.md": &fstest.MapFile{Data: []byte("x")}}
	migs, err := LoadMigrations(good)
	if err != nil || len(migs) != 2 || migs[1].Name != "00002_b_c.sql" {
		t.Errorf("good set: %+v %v", migs, err)
	}
}

// Missing connection settings give a clear error; an unreachable server
// gives an error that never contains the password.
func TestConnectionErrors(t *testing.T) {
	env := EnvFrom(func(string) string { return "" })
	if env.DatabaseURL != "" || env.RedisURL != "" {
		t.Fatalf("env %+v", env)
	}
	ctx := context.Background()
	if _, err := OpenPostgres(ctx, "", ""); !errors.Is(err, ErrNoURL) {
		t.Errorf("empty postgres URL: %v", err)
	}
	if _, err := OpenRedis(ctx, ""); !errors.Is(err, ErrNoURL) {
		t.Errorf("empty redis URL: %v", err)
	}
	marker := strings.Repeat("zq7", 4) // a recognisable stand-in that must not appear in errors
	short, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := OpenPostgres(short, "postgres://shj:"+marker+"@127.0.0.1:1/shj?sslmode=disable&connect_timeout=1", "")
	if err == nil || strings.Contains(err.Error(), marker) {
		t.Errorf("unreachable postgres: %v", err)
	}
	_, err = OpenRedis(short, "redis://:"+marker+"@127.0.0.1:1/1")
	if err == nil || strings.Contains(err.Error(), marker) {
		t.Errorf("unreachable redis: %v", err)
	}
	if r := Redact("postgres://shj:" + marker + "@host:18432/shj"); strings.Contains(r, marker) || !strings.Contains(r, "host:18432") {
		t.Errorf("Redact = %q", r)
	}
}
