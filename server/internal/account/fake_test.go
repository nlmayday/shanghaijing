package account

import (
	"bytes"
	"context"
	"log/slog"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

var t0 = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

// Cheap parameters for tests; production values come from configuration.
var testArgon2 = Argon2Params{MemoryKiB: 64, Time: 1, Threads: 1, SaltBytes: 16, KeyBytes: 32}

var testPolicy = CredentialPolicy{NameMinChars: 4, NameMaxChars: 20, PasswordMinChars: 8, PasswordMaxChars: 64}

// memAccounts is an in-memory Accounts for unit tests.
type memAccounts struct {
	mu    sync.Mutex
	accts map[int64]Account
	creds map[string]Credential
	// testErr fails IsTestAccount (ISS-285).
	testErr error
}

// IsTestAccount reads the stored is_test, the only read of the mark.
func (m *memAccounts) IsTestAccount(_ context.Context, id int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.testErr != nil {
		return false, m.testErr
	}
	a, ok := m.accts[id]
	if !ok {
		return false, ErrNotFound
	}
	return a.IsTest, nil
}

func newMemAccounts() *memAccounts {
	return &memAccounts{accts: map[int64]Account{}, creds: map[string]Credential{}}
}

func (m *memAccounts) CreateAccount(_ context.Context, a Account, c Credential) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.creds[c.Method+"/"+c.Identifier]; ok {
		return ErrIdentifierTaken
	}
	a.RealnameState, a.Status, a.DeletionState = RealnameUnverified, StatusNormal, DeletionNone
	m.accts[a.ID] = a
	m.creds[c.Method+"/"+c.Identifier] = c
	return nil
}

func (m *memAccounts) AccountByID(_ context.Context, id int64) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accts[id]
	if !ok {
		return a, ErrNotFound
	}
	return a, nil
}

func (m *memAccounts) CredentialByIdentifier(_ context.Context, method, ident string) (Credential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.creds[method+"/"+ident]
	if !ok {
		return c, ErrNotFound
	}
	return c, nil
}

func (m *memAccounts) CredentialByAccount(_ context.Context, accountID int64, method string) (Credential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.creds {
		if c.AccountID == accountID && c.Method == method && !c.Revoked {
			return c, nil
		}
	}
	return Credential{}, ErrNotFound
}

func (m *memAccounts) BumpSessionVersion(_ context.Context, accountID, expected int64, now time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accts[accountID]
	if !ok || a.SessionVersion != expected {
		return 0, ErrStaleSessionVersion
	}
	a.SessionVersion++
	a.UpdatedAt = now
	m.accts[accountID] = a
	return a.SessionVersion, nil
}

func (m *memAccounts) UpdateSecretHash(_ context.Context, credID int64, oldHash, newHash string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, c := range m.creds {
		if c.ID == credID && c.SecretHash == oldHash {
			c.SecretHash, c.UpdatedAt = newHash, now
			m.creds[k] = c
			return true, nil
		}
	}
	return false, nil
}

type recEvents struct {
	mu     sync.Mutex
	events []Event
}

func (r *recEvents) Emit(_ context.Context, e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

func (r *recEvents) named(name string) []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Event
	for _, e := range r.events {
		if e.Name == name {
			out = append(out, e)
		}
	}
	return out
}

var testSession = SessionParams{SessionTTLMs: 604800000, TicketTTLMs: 60000, TakeoverTTLMs: 120000}

type harness struct {
	svc      *Service
	accts    *memAccounts
	chars    *memCharacters
	limiter  *fakeLimiter
	sessions *memSessions
	leases   *memLeases
	ender    *recEnder
	clk      *clock.Fake
	logs     *bytes.Buffer
	events   *recEvents
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{accts: newMemAccounts(), chars: newMemCharacters(), limiter: &fakeLimiter{},
		sessions: newMemSessions(), leases: &memLeases{held: map[int64]string{}, acct: map[int64]int64{}}, ender: &recEnder{},
		clk: clock.NewFake(t0), logs: &bytes.Buffer{}, events: &recEvents{}}
	logger := log.New(h.logs, slog.LevelDebug)
	rn, err := NewDevPassthrough(context.Background(), EnvTest, logger)
	if err != nil {
		t.Fatal(err)
	}
	h.svc, err = NewService(Config{Env: EnvTest, Argon2: testArgon2, Policy: testPolicy, RealName: rn, Session: testSession, Characters: testRules, Agreement: testAgreementRules,
		HashConcurrency: 4, HashWait: time.Second},
		Deps{Accounts: h.accts, Characters: h.chars, Limiter: h.limiter, Sessions: h.sessions, Leases: h.leases, Connections: h.ender,
			IDs: id.NewSequence(1), Clock: h.clk, Log: logger, Events: h.events})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// memCharacters is an in-memory Characters for unit tests.
type memCharacters struct {
	mu    sync.Mutex
	chars map[int64]Character
	names map[string]int64
}

func newMemCharacters() *memCharacters {
	return &memCharacters{chars: map[int64]Character{}, names: map[string]int64{}}
}

func (m *memCharacters) CreateCharacter(_ context.Context, c Character, nameNorm string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, o := range m.chars {
		if o.AccountID == c.AccountID && o.CreateRequestID == c.CreateRequestID {
			return ErrDuplicateRequest
		}
		if o.AccountID == c.AccountID && o.Slot == c.Slot {
			return ErrSlotTaken
		}
	}
	if _, ok := m.names[nameNorm]; ok {
		return ErrNameTaken
	}
	if c.Lifecycle == "" {
		c.Lifecycle = LifecycleActive
	}
	m.chars[c.ID] = c
	m.names[nameNorm] = c.ID
	return nil
}

func (m *memCharacters) CharacterByID(_ context.Context, id int64) (Character, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.chars[id]
	if !ok {
		return c, ErrNotFound
	}
	return c, nil
}

func (m *memCharacters) CharacterByRequest(_ context.Context, accountID int64, req string) (Character, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.chars {
		if c.AccountID == accountID && c.CreateRequestID == req {
			return c, nil
		}
	}
	return Character{}, ErrNotFound
}

func (m *memCharacters) CharactersByAccount(_ context.Context, accountID int64) ([]Character, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Character
	for _, c := range m.chars {
		if c.AccountID == accountID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out, nil
}

func (m *memCharacters) NameTaken(_ context.Context, nameNorm string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.names[nameNorm]
	return ok, nil
}
