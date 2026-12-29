package memstore

import (
	"context"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

// sessionTables are the Redis keys of authredis in memory. Time limits
// are not kept: a range process lives for one working session.
type sessionTables struct {
	sess    map[string]account.SessionRecord
	current map[int64]string
	version map[int64]int64
	tickets map[string]account.TicketRecord
	takes   map[string]account.TakeoverRecord
}

func newSessionTables() sessionTables {
	return sessionTables{sess: map[string]account.SessionRecord{}, current: map[int64]string{},
		version: map[int64]int64{}, tickets: map[string]account.TicketRecord{}, takes: map[string]account.TakeoverRecord{}}
}

// Sessions implements account.SessionStore in memory.
type Sessions Store

// PutSession implements account.SessionStore.
func (m *Sessions) PutSession(_ context.Context, h string, rec account.SessionRecord, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions.sess[h] = rec
	m.sessions.current[rec.AccountID] = h
	m.sessions.version[rec.AccountID] = rec.SessionVersion
	return nil
}

// GetSession implements account.SessionStore.
func (m *Sessions) GetSession(_ context.Context, h string) (account.SessionRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.sessions.sess[h]
	return r, ok, nil
}

// DeleteSession implements account.SessionStore.
func (m *Sessions) DeleteSession(_ context.Context, h string, accountID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions.sess, h)
	if m.sessions.current[accountID] == h {
		delete(m.sessions.current, accountID)
	}
	return nil
}

// CurrentSession implements account.SessionStore.
func (m *Sessions) CurrentSession(_ context.Context, accountID int64) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.sessions.current[accountID]
	return h, ok, nil
}

// CachedSessionVersion implements account.SessionStore.
func (m *Sessions) CachedSessionVersion(_ context.Context, accountID int64) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.sessions.version[accountID]
	return v, ok, nil
}

// SetSessionVersion implements account.SessionStore.
func (m *Sessions) SetSessionVersion(_ context.Context, accountID, v, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions.version[accountID] = v
	return nil
}

// PutTicket implements account.SessionStore.
func (m *Sessions) PutTicket(_ context.Context, h string, rec account.TicketRecord, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions.tickets[h] = rec
	return nil
}

// TakeTicket implements account.SessionStore: a ticket is taken once.
func (m *Sessions) TakeTicket(_ context.Context, h string) (account.TicketRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.sessions.tickets[h]
	delete(m.sessions.tickets, h)
	return r, ok, nil
}

// PutTakeover implements account.SessionStore.
func (m *Sessions) PutTakeover(_ context.Context, h string, rec account.TakeoverRecord, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions.takes[h] = rec
	return nil
}

// TakeTakeover implements account.SessionStore.
func (m *Sessions) TakeTakeover(_ context.Context, h string) (account.TakeoverRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.sessions.takes[h]
	delete(m.sessions.takes, h)
	return r, ok, nil
}

// Limiter implements account.AuthLimiter: everything is allowed.
type Limiter struct{}

// CheckLogin implements account.AuthLimiter.
func (Limiter) CheckLogin(context.Context, account.AuthKeys, int64) (account.Verdict, error) {
	return account.VerdictAllowed, nil
}

// RecordLoginFailure implements account.AuthLimiter.
func (Limiter) RecordLoginFailure(context.Context, string, string, int64) (bool, error) {
	return false, nil
}

// CheckRegister implements account.AuthLimiter.
func (Limiter) CheckRegister(context.Context, account.AuthKeys, string, int64) (account.Verdict, error) {
	return account.VerdictAllowed, nil
}

// leaseTables are the online leases with their expiries.
type leaseTables struct {
	char map[int64]heldLease
	acct map[int64]int64 // account → character
}

type heldLease struct {
	holder  string
	account int64
	expires time.Time
}

func newLeaseTables() leaseTables {
	return leaseTables{char: map[int64]heldLease{}, acct: map[int64]int64{}}
}

// Leases implements gateway.LeaseStore and account.LeaseReader in memory.
type Leases Store

// live returns the unexpired lease of characterID; an expired one is
// forgotten. Callers hold mu.
func (m *Leases) live(characterID int64) (heldLease, bool) {
	l, ok := m.leases.char[characterID]
	if ok && !m.clk.Now().Before(l.expires) {
		delete(m.leases.char, characterID)
		if m.leases.acct[l.account] == characterID {
			delete(m.leases.acct, l.account)
		}
		return heldLease{}, false
	}
	return l, ok
}

func (m *Leases) take(characterID, accountID int64, holder string, ttl time.Duration) bool {
	if l, ok := m.live(characterID); ok && l.holder != holder {
		return false
	}
	m.leases.char[characterID] = heldLease{holder: holder, account: accountID, expires: m.clk.Now().Add(ttl)}
	m.leases.acct[accountID] = characterID
	return true
}

// AcquireLease implements gateway.LeaseStore.
func (m *Leases) AcquireLease(_ context.Context, characterID, accountID int64, holder string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.live(characterID); ok {
		return false, nil
	}
	return m.take(characterID, accountID, holder, ttl), nil
}

// RenewLease implements gateway.LeaseStore.
func (m *Leases) RenewLease(_ context.Context, characterID, accountID int64, holder string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.take(characterID, accountID, holder, ttl), nil
}

// ReleaseLease implements gateway.LeaseStore: only the holder frees it.
func (m *Leases) ReleaseLease(_ context.Context, characterID, accountID int64, holder string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if l, ok := m.live(characterID); ok && l.holder == holder {
		delete(m.leases.char, characterID)
		if m.leases.acct[accountID] == characterID {
			delete(m.leases.acct, accountID)
		}
	}
	return nil
}

// CharacterLease implements account.LeaseReader.
func (m *Leases) CharacterLease(_ context.Context, characterID int64) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.live(characterID)
	return l.holder, ok, nil
}

// AccountLease implements account.LeaseReader.
func (m *Leases) AccountLease(_ context.Context, accountID int64) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.leases.acct[accountID]
	if !ok {
		return 0, false, nil
	}
	if _, live := m.live(c); !live {
		return 0, false, nil
	}
	return c, true, nil
}
