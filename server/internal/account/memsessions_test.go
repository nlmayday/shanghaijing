package account

import (
	"context"
	"sync"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// memSessions keeps sessions and tickets in memory.
type memSessions struct {
	mu      sync.Mutex
	sess    map[string]SessionRecord
	current map[int64]string
	sv      map[int64]int64
	tickets map[string]TicketRecord
	takes   map[string]TakeoverRecord
	err     error
}

func newMemSessions() *memSessions {
	return &memSessions{sess: map[string]SessionRecord{}, current: map[int64]string{}, sv: map[int64]int64{},
		tickets: map[string]TicketRecord{}, takes: map[string]TakeoverRecord{}}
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

func (m *memSessions) PutTakeover(_ context.Context, h string, rec TakeoverRecord, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.takes[h] = rec
	return m.err
}

func (m *memSessions) TakeTakeover(_ context.Context, h string) (TakeoverRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.takes[h]
	delete(m.takes, h)
	return r, ok, m.err
}

// memLeases is an in-memory LeaseReader: character leases and the
// account's online character.
type memLeases struct {
	mu   sync.Mutex
	held map[int64]string
	acct map[int64]int64
}

func (m *memLeases) CharacterLease(_ context.Context, id int64) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.held[id]
	return h, ok, nil
}

func (m *memLeases) AccountLease(_ context.Context, accountID int64) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.acct[accountID]
	return c, ok, nil
}

// hold sets a character lease and the account's online character.
func (m *memLeases) hold(accountID, characterID int64, l Lease) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held[characterID] = l.String()
	m.acct[accountID] = characterID
}

// free deletes them.
func (m *memLeases) free(accountID, characterID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.held, characterID)
	delete(m.acct, accountID)
}

// recEnder records EndOlderSessions calls; onEnd runs inside the call (the
// gateway's leave and lease release).
type recEnder struct {
	mu    sync.Mutex
	calls []enderCall
	onEnd func(accountID, version int64)
	err   error
}

type enderCall struct {
	AccountID, Version int64
	Reason             pb.TakeoverReason
}

func (r *recEnder) EndOlderSessions(_ context.Context, accountID, version int64, reason pb.TakeoverReason) error {
	r.mu.Lock()
	r.calls = append(r.calls, enderCall{accountID, version, reason})
	f, err := r.onEnd, r.err
	r.mu.Unlock()
	if f != nil {
		f(accountID, version)
	}
	return err
}

func (r *recEnder) list() []enderCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]enderCall(nil), r.calls...)
}
