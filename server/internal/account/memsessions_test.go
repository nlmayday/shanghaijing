package account

import (
	"context"
	"sync"
)

// memSessions keeps sessions in memory.
type memSessions struct {
	mu   sync.Mutex
	sess map[string]SessionRecord
	err  error
}

func newMemSessions() *memSessions { return &memSessions{sess: map[string]SessionRecord{}} }

func (m *memSessions) PutSession(_ context.Context, h string, rec SessionRecord, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.sess[h] = rec
	return nil
}
