package tx

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// fakePurger keeps result rows by retention deadline per scope and records
// every statement.
type fakePurger struct {
	mu    sync.Mutex
	rows  map[Scope][]time.Time
	calls []purgeCall
	err   error
}

type purgeCall struct {
	scope  Scope
	cutoff time.Time
	limit  int
}

func (f *fakePurger) PurgeExpired(_ context.Context, s Scope, cutoff time.Time, limit int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, purgeCall{s, cutoff, limit})
	if f.err != nil {
		return 0, f.err
	}
	var kept []time.Time
	n := 0
	for _, r := range f.rows[s] {
		if n < limit && r.Before(cutoff) {
			n++
			continue
		}
		kept = append(kept, r)
	}
	f.rows[s] = kept
	return n, nil
}

func newCleanerFx(t *testing.T, batch int) (*Cleaner, *fakePurger, *clock.Fake) {
	t.Helper()
	clk := clock.NewFake(t0)
	p := &fakePurger{rows: map[Scope][]time.Time{}}
	c, err := NewCleaner(p, clk, batch, time.Minute, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return c, p, clk
}

// P2-B04（ISS-245，DEC-2026-168①）：按保留期分批删除两张结果表里过期的结果行；
// 截止时刻取 platform 时钟，未过期的行不动.
func TestCleanerDeletesExpiredResultsInBatches(t *testing.T) {
	c, p, clk := newCleanerFx(t, 2)
	for i := range 5 {
		p.rows[ScopeCharacter] = append(p.rows[ScopeCharacter], t0.Add(time.Duration(i-3)*time.Hour)) // -3h..+1h: 4 expired
	}
	p.rows[ScopeAccount] = []time.Time{t0.Add(-time.Minute), t0.Add(time.Minute)}
	clk.Advance(time.Second)
	n, err := c.RunOnce(context.Background())
	if err != nil || n != 5 {
		t.Fatalf("deleted %d (%v), want 5", n, err)
	}
	if len(p.rows[ScopeCharacter]) != 1 || len(p.rows[ScopeAccount]) != 1 {
		t.Errorf("left %v / %v", p.rows[ScopeCharacter], p.rows[ScopeAccount])
	}
	for _, call := range p.calls {
		if !call.cutoff.Equal(t0.Add(time.Second)) || call.limit != 2 {
			t.Errorf("call %+v: want cutoff = clock now, limit = batch", call)
		}
	}
	var scopes []Scope
	for _, call := range p.calls {
		scopes = append(scopes, call.scope)
	}
	// character: 2, 2, 0 (short batch ends); account: 1 (short).
	if want := []Scope{ScopeCharacter, ScopeCharacter, ScopeCharacter, ScopeAccount}; !slices.Equal(scopes, want) {
		t.Errorf("statements %v, want %v", scopes, want)
	}
}

func TestCleanerReportsStoreErrors(t *testing.T) {
	c, p, _ := newCleanerFx(t, 10)
	p.err = errInjected
	if _, err := c.RunOnce(context.Background()); err == nil {
		t.Error("store failure not reported")
	}
}

func TestNewCleanerNeedsItsParts(t *testing.T) {
	clk := clock.NewFake(t0)
	p := &fakePurger{}
	for name, mk := range map[string]func() (*Cleaner, error){
		"no store":    func() (*Cleaner, error) { return NewCleaner(nil, clk, 1, time.Minute, nil) },
		"no clock":    func() (*Cleaner, error) { return NewCleaner(p, nil, 1, time.Minute, nil) },
		"no batch":    func() (*Cleaner, error) { return NewCleaner(p, clk, 0, time.Minute, nil) },
		"no interval": func() (*Cleaner, error) { return NewCleaner(p, clk, 1, 0, nil) },
	} {
		if _, err := mk(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
