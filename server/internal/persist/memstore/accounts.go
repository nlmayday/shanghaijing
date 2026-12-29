package memstore

import (
	"context"
	"maps"
	"sort"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

// Accounts implements account.Accounts in memory.
type Accounts Store

func credKey(method, ident string) string { return method + "/" + ident }

// CreateAccount stores a and c; every account of the local range is a test
// account, whatever a says.
func (m *Accounts) CreateAccount(_ context.Context, a account.Account, c account.Credential) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.creds[credKey(c.Method, c.Identifier)]; ok {
		return account.ErrIdentifierTaken
	}
	a.IsTest = true
	a.RealnameState, a.Status, a.DeletionState = account.RealnameUnverified, account.StatusNormal, account.DeletionNone
	m.accts[a.ID] = a
	m.creds[credKey(c.Method, c.Identifier)] = c
	return nil
}

// AccountByID implements account.Accounts.
func (m *Accounts) AccountByID(_ context.Context, id int64) (account.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accts[id]
	if !ok {
		return a, account.ErrNotFound
	}
	return a, nil
}

// CredentialByIdentifier implements account.Accounts.
func (m *Accounts) CredentialByIdentifier(_ context.Context, method, ident string) (account.Credential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.creds[credKey(method, ident)]
	if !ok {
		return c, account.ErrNotFound
	}
	return c, nil
}

// CredentialByAccount implements account.Accounts.
func (m *Accounts) CredentialByAccount(_ context.Context, accountID int64, method string) (account.Credential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.creds {
		if c.AccountID == accountID && c.Method == method && !c.Revoked {
			return c, nil
		}
	}
	return account.Credential{}, account.ErrNotFound
}

// BumpSessionVersion implements account.Accounts.
func (m *Accounts) BumpSessionVersion(_ context.Context, accountID, expected int64, now time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accts[accountID]
	if !ok || a.SessionVersion != expected {
		return 0, account.ErrStaleSessionVersion
	}
	a.SessionVersion++
	a.UpdatedAt = now
	m.accts[accountID] = a
	return a.SessionVersion, nil
}

// UpdateSecretHash implements account.Accounts.
func (m *Accounts) UpdateSecretHash(_ context.Context, credID int64, oldHash, newHash string, now time.Time) (bool, error) {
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

// IsTestAccount implements account.Accounts and the test mark readers.
func (m *Accounts) IsTestAccount(_ context.Context, id int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accts[id]
	if !ok {
		return false, account.ErrNotFound
	}
	return a.IsTest, nil
}

// Characters implements account.Characters and the gateway's
// CharacterReader in memory.
type Characters Store

// CreateCharacter implements account.Characters.
func (m *Characters) CreateCharacter(_ context.Context, c account.Character, nameNorm string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, o := range m.chars {
		if o.AccountID == c.AccountID && o.CreateRequestID == c.CreateRequestID {
			return account.ErrDuplicateRequest
		}
		if o.AccountID == c.AccountID && o.Slot == c.Slot {
			return account.ErrSlotTaken
		}
	}
	if _, ok := m.names[nameNorm]; ok {
		return account.ErrNameTaken
	}
	if c.Lifecycle == "" {
		c.Lifecycle = account.LifecycleActive
	}
	c.Appearance = maps.Clone(c.Appearance)
	m.chars[c.ID] = c
	m.names[nameNorm] = c.ID
	return nil
}

// CharacterByID implements account.Characters.
func (m *Characters) CharacterByID(_ context.Context, id int64) (account.Character, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.chars[id]
	if !ok {
		return c, account.ErrNotFound
	}
	return c, nil
}

// CharacterByRequest implements account.Characters.
func (m *Characters) CharacterByRequest(_ context.Context, accountID int64, req string) (account.Character, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.chars {
		if c.AccountID == accountID && c.CreateRequestID == req {
			return c, nil
		}
	}
	return account.Character{}, account.ErrNotFound
}

// CharactersByAccount implements account.Characters, by slot.
func (m *Characters) CharactersByAccount(_ context.Context, accountID int64) ([]account.Character, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []account.Character
	for _, c := range m.chars {
		if c.AccountID == accountID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out, nil
}

// NameTaken implements account.Characters.
func (m *Characters) NameTaken(_ context.Context, nameNorm string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.names[nameNorm]
	return ok, nil
}

// RecordLogin implements the gateway's CharacterReader.
func (m *Characters) RecordLogin(_ context.Context, characterID int64, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.chars[characterID]
	if !ok {
		return account.ErrNotFound
	}
	c.LastLoginAt = &at
	m.chars[characterID] = c
	return nil
}
