package persisttest

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
)

// Every migration runs on the temporary schema up to the latest version; a
// second run changes nothing.
func TestMigrateToLatestIsIdempotent(t *testing.T) {
	t.Parallel()
	f := New(t)
	ctx := context.Background()
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.Pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != len(migs) {
		t.Fatalf("%d migrations recorded, want %d", n, len(migs))
	}
	applied, err := persist.Migrate(ctx, f.Pool, migs)
	if err != nil || applied != 0 {
		t.Errorf("second run applied %d, %v", applied, err)
	}
	var schema string
	if err := f.Pool.QueryRow(ctx, "SELECT current_schema()").Scan(&schema); err != nil || schema != f.Schema {
		t.Errorf("search_path %q, want %q (%v)", schema, f.Schema, err)
	}
	// A changed migration body is refused.
	tampered := append([]persist.Migration(nil), migs...)
	tampered[0].SHA256 = strings.Repeat("0", 64)
	if _, err := persist.Migrate(ctx, f.Pool, tampered); err == nil {
		t.Error("changed migration accepted")
	}
}

// The fixture holds one small pool on its own schema and no second
// (admin) pool: every connection a test can open counts against poolMaxConns.
func TestFixtureHoldsOneSmallPool(t *testing.T) {
	t.Parallel()
	f := New(t)
	if got := f.Pool.Config().MaxConns; got != poolMaxConns {
		t.Errorf("pool MaxConns = %d, want %d", got, poolMaxConns)
	}
	ctx := context.Background()
	var n int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1`,
		f.Schema).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n < 1 || n > poolMaxConns {
		t.Errorf("%d server connections tagged %s, want 1..%d", n, f.Schema, poolMaxConns)
	}
}

// Slots bound how many tests hold fixtures at once, across every test
// process on this machine: slotCount distinct holders take every slot, the
// next one is refused until one is released; the same holder shares its slot.
func TestSlotsBoundConcurrentHolders(t *testing.T) {
	dir := t.TempDir()
	table := newSlotTable(dir)
	var releases []func()
	for i := range slotCount {
		rel, ok, err := table.tryAcquire(fmt.Sprintf("holder-%d", i))
		if err != nil || !ok {
			t.Fatalf("slot %d: ok %v, %v", i, ok, err)
		}
		releases = append(releases, rel)
	}
	// A second process sees the same files: a separate table stands in for it.
	other := newSlotTable(dir)
	if _, ok, err := other.tryAcquire("other-process"); err != nil || ok {
		t.Fatalf("slot beyond %d granted to another process (%v)", slotCount, err)
	}
	if _, ok, err := table.tryAcquire("one-more"); err != nil || ok {
		t.Fatalf("slot beyond %d granted (%v)", slotCount, err)
	}
	// A test with two fixtures shares one slot; it is freed with the last.
	again, ok, err := table.tryAcquire("holder-0")
	if err != nil || !ok {
		t.Fatalf("same holder refused its own slot (%v)", err)
	}
	again()
	if _, ok, _ := other.tryAcquire("other-process"); ok {
		t.Fatal("slot freed while holder-0 still holds a reference")
	}
	releases[0]()
	rel, ok, err := other.tryAcquire("other-process")
	if err != nil || !ok {
		t.Fatalf("released slot not granted (%v)", err)
	}
	rel()
	for _, r := range releases[1:] {
		r()
	}
}

// Two parallel tests see only their own schema and key prefix.
func TestParallelFixturesAreIsolated(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, b := New(t), New(t)
	if a.Schema == b.Schema || a.Prefix == b.Prefix {
		t.Fatal("fixtures share a schema or prefix")
	}
	if _, err := a.Pool.Exec(ctx, "CREATE TABLE only_in_a (id int)"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Pool.Exec(ctx, "SELECT * FROM only_in_a"); err == nil {
		t.Error("b sees a's table")
	}
	if err := a.Redis.Set(ctx, a.Key("k"), "a", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if v, _ := b.Redis.Get(ctx, b.Key("k")).Result(); v != "" {
		t.Errorf("b sees %q under its prefix", v)
	}
	if !strings.HasPrefix(a.Key("x", "y"), a.Prefix) {
		t.Errorf("key %q", a.Key("x", "y"))
	}
}

// fakeTB records cleanups so the test can run them as a failed test would.
type fakeTB struct {
	testing.TB
	mu       sync.Mutex
	cleanups []func()
	failed   bool
}

func (f *fakeTB) Cleanup(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleanups = append(f.cleanups, fn)
}

func (f *fakeTB) Errorf(format string, a ...any) { f.failed = true; f.TB.Logf("fake: "+format, a...) }

func (f *fakeTB) runCleanups() {
	for i := len(f.cleanups) - 1; i >= 0; i-- {
		f.cleanups[i]()
	}
}

// Cleanup drops the schema and the prefixed keys even when the test failed.
func TestCleanupAfterFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	probe := New(t)
	ft := &fakeTB{TB: t}
	f := New(ft)
	if err := f.Redis.Set(ctx, f.Key("left"), "1", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	ft.Errorf("simulated failure in the middle of a test")
	ft.runCleanups()
	var n int
	if err := probe.Pool.QueryRow(ctx, "SELECT count(*) FROM pg_namespace WHERE nspname = $1", f.Schema).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("schema %s still exists", f.Schema)
	}
	keys, err := probe.Redis.Keys(ctx, f.Prefix+"*").Result()
	if err != nil || len(keys) != 0 {
		t.Errorf("keys left under %s: %v %v", f.Prefix, keys, err)
	}
}

// Sweep removes stale schemas and prefixes of crashed runs, and only those.
func TestSweepRemovesStaleLeftovers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	probe := New(t)
	ft := &fakeTB{TB: t}
	stale := New(ft)
	defer ft.runCleanups()
	future := time.Now().Add(2 * time.Hour)
	only := func(name string) bool { return name == stale.Schema || name == stale.Prefix }
	schemas, keys, err := Sweep(ctx, probe.Pool, probe.Redis, time.Hour, future, only)
	if err != nil {
		t.Fatal(err)
	}
	if len(schemas) != 1 || schemas[0] != stale.Schema || keys == 0 {
		t.Errorf("swept %v, %d keys", schemas, keys)
	}
	if _, err := probe.Pool.Exec(ctx, fmt.Sprintf("SELECT 1 FROM %s.schema_migrations", probe.Schema)); err != nil {
		t.Errorf("probe schema swept: %v", err)
	}
	// Nothing is younger than the cutoff when now is the present.
	none, _, err := Sweep(ctx, probe.Pool, probe.Redis, time.Hour, time.Now(), only)
	if err != nil || len(none) != 0 {
		t.Errorf("fresh sweep dropped %v, %v", none, err)
	}
}
