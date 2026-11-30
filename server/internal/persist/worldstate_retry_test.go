package persist

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// flakyStore fails the first failN saves.
type flakyStore struct {
	mu          sync.Mutex
	failN       int
	saves, load int
}

func (f *flakyStore) Load(context.Context, port.CharacterID) (port.CharacterState, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load++
	return port.CharacterState{}, false, errors.New("db down")
}

func (f *flakyStore) Save(context.Context, port.CharacterState) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saves++
	if f.saves <= f.failN {
		return false, errors.New("db down")
	}
	return true, nil
}

func retrying(t *testing.T, inner port.StateStore, buf *bytes.Buffer) *RetryingStateStore {
	t.Helper()
	r, err := NewRetryingStateStore(inner, SaveRetry{Attempts: 3, Backoff: 0}, log.New(buf, slog.LevelDebug))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A save that fails transiently is retried, each failure logged as a
// warning; once it succeeds nothing is counted for alerting.
func TestRetryingSaveRecovers(t *testing.T) {
	inner := &flakyStore{failN: 2}
	var buf bytes.Buffer
	r := retrying(t, inner, &buf)
	applied, err := r.Save(context.Background(), port.CharacterState{Character: 1})
	if err != nil || !applied || inner.saves != 3 {
		t.Fatalf("applied=%v err=%v saves=%d", applied, err, inner.saves)
	}
	if n := strings.Count(buf.String(), "world state save failed, retrying"); n != 2 || r.Failures.Load() != 0 {
		t.Errorf("%d warnings, %d failures", n, r.Failures.Load())
	}
}

// A save failing every attempt returns the error, logs an error line and
// counts one failure; Load is never retried.
func TestRetryingSaveGivesUpAndAlerts(t *testing.T) {
	inner := &flakyStore{failN: 99}
	var buf bytes.Buffer
	r := retrying(t, inner, &buf)
	if applied, err := r.Save(context.Background(), port.CharacterState{Character: 1}); err == nil || applied {
		t.Fatalf("applied=%v err=%v", applied, err)
	}
	if inner.saves != 3 || r.Failures.Load() != 1 || !strings.Contains(buf.String(), "world state save gave up") {
		t.Errorf("saves=%d failures=%d log=%s", inner.saves, r.Failures.Load(), buf.String())
	}
	if _, _, err := r.Load(context.Background(), 1); err == nil || inner.load != 1 {
		t.Errorf("load err=%v calls=%d", err, inner.load)
	}
}

// Missing configuration is refused.
func TestRetryingStoreConfig(t *testing.T) {
	if _, err := NewRetryingStateStore(&flakyStore{}, SaveRetry{Attempts: 0}, log.New(&bytes.Buffer{}, slog.LevelError)); err == nil {
		t.Error("zero attempts accepted")
	}
}
