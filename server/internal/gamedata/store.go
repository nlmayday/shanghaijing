package gamedata

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// Store holds the current snapshot behind an atomic pointer: readers never
// see half of a reload (NFR-REL-005). It keeps the previous snapshots for
// Rollback.
type Store struct {
	current atomic.Pointer[Snapshot]
	mu      sync.Mutex // serializes writers
	history []*Snapshot
	logger  log.Logger
}

// NewStore returns an empty store; logger receives config.release.changed
// records (06_data/03§11; the event itself is sent by a later phase).
func NewStore(logger log.Logger) *Store {
	if logger == nil {
		logger = log.Discard()
	}
	return &Store{logger: logger}
}

// Current returns the snapshot in force, or nil before the first Swap.
func (s *Store) Current() *Snapshot { return s.current.Load() }

// Swap installs next and remembers the snapshot it replaces.
func (s *Store) Swap(next *Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.current.Swap(next)
	if prev != nil {
		s.history = append(s.history, prev)
	}
	s.logChange("swap", prev, next)
}

// Reload loads dir and swaps it in. On failure the current snapshot stays
// (06_data/04§14 item 7: keep the last known good version).
func (s *Store) Reload(l *Loader, dir string) (*Snapshot, error) {
	next, err := l.Load(dir)
	if err != nil {
		s.logger.Warn(context.Background(), "config.release.rejected", slog.String("error", err.Error()), currentHash(s.Current()))
		return nil, err
	}
	s.Swap(next)
	return next, nil
}

// ErrNoPrevious is returned by Rollback when there is nothing to go back to.
var ErrNoPrevious = errors.New("gamedata: no previous snapshot")

// Rollback restores the snapshot before the current one.
func (s *Store) Rollback() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.history) == 0 {
		return ErrNoPrevious
	}
	prev := s.history[len(s.history)-1]
	s.history = s.history[:len(s.history)-1]
	from := s.current.Swap(prev)
	s.logChange("rollback", from, prev)
	return nil
}

func (s *Store) logChange(action string, from, to *Snapshot) {
	attrs := []slog.Attr{
		slog.String("action", action),
		slog.String("release", to.Version()),
		slog.String("from", hashOf(from)),
		slog.String("to", to.Hash()),
		log.ConfigHash(to.Hash()),
		log.ConfigVersion(to.Version()),
		slog.String("validation_id", to.identity.ValidationID),
	}
	s.logger.Info(context.Background(), "config.release.changed", attrs...)
}

func hashOf(s *Snapshot) string {
	if s == nil {
		return ""
	}
	return s.Hash()
}

func currentHash(s *Snapshot) slog.Attr { return log.ConfigHash(hashOf(s)) }
