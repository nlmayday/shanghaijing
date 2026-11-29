package account

import (
	"context"
	"sync"
)

// memSessions keeps sessions and tickets in memory.
type memSessions struct {
	mu      sync.Mutex
	sess    map[string]SessionRecord
	current map[int64]string
	sv      map[int64]int64
	tickets map[string]TicketRecord
	err     error
}

func newMemSessions() *memSessions {
	return &memSessions{sess: map[string]SessionRecord{}, current: map[int64]string{}, sv: map[int64]int64{},
		tickets: map[string]TicketRecord{}}
}

func (m *memSessions) PutSession(_ context.Context, h string, rec SessionRecord, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.sess[h] = rec
	m.current[rec.AccountID] = h
	m.sv[rec.AccountID] = rec.SessionVersion
	return nil
}

func (m *memSessions) GetSession(_ context.Context, h string) (SessionRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.sess[h]
	return r, ok, m.err
}

func (m *memSessions) DeleteSession(_ context.Context, h string, accountID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sess, h)
	if m.current[accountID] == h {
		delete(m.current, accountID)
	}
	return m.err
}

func (m *memSessions) CurrentSession(_ context.Context, accountID int64) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.current[accountID]
	return h, ok, m.err
}

func (m *memSessions) CachedSessionVersion(_ context.Context, accountID int64) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.sv[accountID]
	return v, ok, m.err
}

func (m *memSessions) SetSessionVersion(_ context.Context, accountID, v, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sv[accountID] = v
	return m.err
}

func (m *memSessions) PutTicket(_ context.Context, h string, rec TicketRecord, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tickets[h] = rec
	return m.err
}

func (m *memSessions) TakeTicket(_ context.Context, h string) (TicketRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.tickets[h]
	delete(m.tickets, h)
	return r, ok, m.err
}

// memLeases is an in-memory LeaseReader.
type memLeases struct{ held map[int64]string }

func (m *memLeases) CharacterLease(_ context.Context, id int64) (string, bool, error) {
	h, ok := m.held[id]
	return h, ok, nil
}
