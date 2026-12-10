package persisttest

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Connection budget of the integration tests (README §3). The dev
// PostgreSQL allows few clients, and `go test ./...` runs one process per
// package, each running its parallel tests at once. A fixture therefore
// holds one pool of at most poolMaxConns connections, and a test may hold
// fixtures only while it owns one of slotCount machine-wide slots (lock
// files under the temp dir, shared by every test process and worktree on
// this machine). At most slotCount × poolMaxConns test connections exist at
// a time, plus the few of tests that open two fixtures in one slot.
const (
	slotCount    = 8
	poolMaxConns = 4
	slotDirName  = "shj-persisttest-slots"
	// slotWait bounds the wait for a free slot; past it the test fails with
	// the reason instead of hanging until the package timeout.
	slotWait = 5 * time.Minute
	slotPoll = 25 * time.Millisecond
)

// slotTable hands out the slots of one directory. Holders are keyed by
// name (the test name): a test that opens several fixtures shares one slot,
// freed with its last reference.
type slotTable struct {
	dir  string
	mu   sync.Mutex
	held map[string]*heldSlot
}

type heldSlot struct {
	file *os.File
	refs int
}

var processSlots = newSlotTable(filepath.Join(os.TempDir(), slotDirName))

func newSlotTable(dir string) *slotTable {
	return &slotTable{dir: dir, held: map[string]*heldSlot{}}
}

// acquire waits up to wait for a slot for name and returns its release.
func (s *slotTable) acquire(name string, wait time.Duration) (func(), error) {
	deadline := time.Now().Add(wait)
	for {
		release, ok, err := s.tryAcquire(name)
		if err != nil || ok {
			return release, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("no free test slot in %s after %v (%d slots busy)", s.dir, wait, slotCount)
		}
		time.Sleep(slotPoll)
	}
}

// tryAcquire takes a slot for name without waiting; ok is false when every
// slot is held by another holder.
func (s *slotTable) tryAcquire(name string) (func(), bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h, ok := s.held[name]; ok {
		h.refs++
		return s.releaser(name), true, nil
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, false, fmt.Errorf("slot dir: %w", err)
	}
	for i := range slotCount {
		f, ok, err := tryLockFile(filepath.Join(s.dir, fmt.Sprintf("slot-%d.lock", i)))
		if err != nil {
			return nil, false, err
		}
		if ok {
			s.held[name] = &heldSlot{file: f, refs: 1}
			return s.releaser(name), true, nil
		}
	}
	return nil, false, nil
}

// releaser drops one reference of name; the last one unlocks the slot
// (closing the file releases the lock, as the process exit does on a crash).
func (s *slotTable) releaser(name string) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			h := s.held[name]
			if h == nil {
				return
			}
			if h.refs--; h.refs == 0 {
				_ = h.file.Close()
				delete(s.held, name)
			}
		})
	}
}
