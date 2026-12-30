package id

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

func TestSequenceDeterministic(t *testing.T) {
	a, b := NewSequence(100), NewSequence(100)
	for i := int64(0); i < 5; i++ {
		x, y := a.Next(), b.Next()
		if x != ID(100+i) || x != y {
			t.Fatalf("step %d: got %d and %d, want %d", i, x, y, 100+i)
		}
	}
}

func TestSequenceConcurrentUnique(t *testing.T) {
	assertConcurrentUnique(t, NewSequence(1))
}

func assertConcurrentUnique(t *testing.T, g Generator) {
	t.Helper()
	const workers, per = 8, 1000
	var mu sync.Mutex
	seen := make(map[ID]bool, workers*per)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make([]ID, per)
			for i := range local {
				local[i] = g.Next()
			}
			mu.Lock()
			defer mu.Unlock()
			for _, v := range local {
				if seen[v] {
					t.Errorf("duplicate ID %d", v)
				}
				seen[v] = true
			}
		}()
	}
	wg.Wait()
	if len(seen) != workers*per {
		t.Fatalf("got %d unique IDs, want %d", len(seen), workers*per)
	}
}

func TestIDFormatting(t *testing.T) {
	i := ID(1234567890123)
	if i.String() != "1234567890123" {
		t.Fatalf("String()=%q", i.String())
	}
	if i.Uint64() != 1234567890123 {
		t.Fatalf("Uint64()=%d", i.Uint64())
	}
}

func newFakeSnowflake(t *testing.T, node int) (*Snowflake, *clock.Fake) {
	t.Helper()
	f := clock.NewFake(DefaultEpoch.Add(10 * time.Second))
	g, err := NewSnowflake(f, node, DefaultEpoch)
	if err != nil {
		t.Fatalf("NewSnowflake: %v", err)
	}
	return g, f
}

func TestSnowflakeLayout(t *testing.T) {
	g, f := newFakeSnowflake(t, 37)
	first := g.Next()
	ms, node, seq := Split(first)
	if ms != 10000 || node != 37 || seq != 0 {
		t.Fatalf("Split(first)=(%d,%d,%d), want (10000,37,0)", ms, node, seq)
	}
	second := g.Next()
	if _, _, seq := Split(second); seq != 1 {
		t.Fatalf("second seq=%d, want 1", seq)
	}
	f.Advance(5 * time.Millisecond)
	third := g.Next()
	ms, _, seq = Split(third)
	if ms != 10005 || seq != 0 {
		t.Fatalf("after advance Split=(%d,_,%d), want (10005,_,0)", ms, seq)
	}
	if !(first > 0 && first < second && second < third) {
		t.Fatalf("IDs not positive and increasing: %d %d %d", first, second, third)
	}
}

func TestSnowflakeSequenceOverflowStaysMonotonic(t *testing.T) {
	g, _ := newFakeSnowflake(t, 1)
	prev := g.Next()
	for range maxSeq + 10 {
		next := g.Next()
		if next <= prev {
			t.Fatalf("not increasing: %d after %d", next, prev)
		}
		prev = next
	}
	if ms, _, _ := Split(prev); ms != 10001 {
		t.Fatalf("overflow should borrow the next millisecond, got ms=%d", ms)
	}
}

func TestSnowflakeClockRollback(t *testing.T) {
	g, f := newFakeSnowflake(t, 2)
	a := g.Next()
	f.Advance(-time.Second)
	b := g.Next()
	if b <= a {
		t.Fatalf("ID after clock rollback %d <= %d", b, a)
	}
}

func TestSnowflakeBeforeEpochClampsToZero(t *testing.T) {
	f := clock.NewFake(DefaultEpoch.Add(-time.Hour))
	g, err := NewSnowflake(f, 0, DefaultEpoch)
	if err != nil {
		t.Fatalf("NewSnowflake: %v", err)
	}
	if ms, _, _ := Split(g.Next()); ms != 0 {
		t.Fatalf("ms=%d, want 0", ms)
	}
}

func TestSnowflakeRejectsBadArgs(t *testing.T) {
	f := clock.NewFake(DefaultEpoch)
	for _, node := range []int{-1, MaxNode + 1} {
		if _, err := NewSnowflake(f, node, DefaultEpoch); err == nil {
			t.Fatalf("node %d: want error", node)
		}
	}
	if _, err := NewSnowflake(nil, 0, DefaultEpoch); err == nil {
		t.Fatal("nil clock: want error")
	}
}

// ISS-407④ (总指挥 2026-12-31): node 1023 is reserved for migrations and
// backfills that write IDs in SQL; no running generator may use it.
func TestSnowflakeRefusesMigrationNode(t *testing.T) {
	if MigrationNode != 1023 {
		t.Fatalf("MigrationNode = %d, want 1023", MigrationNode)
	}
	_, err := NewSnowflake(clock.NewFake(DefaultEpoch), MigrationNode, DefaultEpoch)
	if !errors.Is(err, ErrReservedNode) {
		t.Fatalf("node %d: %v, want ErrReservedNode", MigrationNode, err)
	}
	if _, err := NewSnowflake(clock.NewFake(DefaultEpoch), MigrationNode-1, DefaultEpoch); err != nil {
		t.Fatalf("node %d: %v", MigrationNode-1, err)
	}
}

func TestSnowflakeConcurrentUnique(t *testing.T) {
	g, err := NewSnowflake(clock.System{}, 5, DefaultEpoch)
	if err != nil {
		t.Fatalf("NewSnowflake: %v", err)
	}
	assertConcurrentUnique(t, g)
}
