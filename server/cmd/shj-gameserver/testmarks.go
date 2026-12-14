package main

import (
	"context"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// testMarkStore is persist/accountdb.Store: a character's account, and the
// only read of the account test mark (P2-B17).
type testMarkStore interface {
	CharacterByID(ctx context.Context, id int64) (account.Character, error)
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// characterTestMarks adapts accountdb to the world's port.TestMarks
// (ISS-285, 总指挥 2026-12-10): the test mark is the account's, read by
// character ID whether or not the character is still in the world. A
// missing character or account is an error (account.ErrNotFound), never a
// formal character.
type characterTestMarks struct{ store testMarkStore }

var _ port.TestMarks = characterTestMarks{}

// TestCharacter implements port.TestMarks.
func (m characterTestMarks) TestCharacter(ctx context.Context, c port.CharacterID) (bool, error) {
	ch, err := m.store.CharacterByID(ctx, int64(c))
	if err != nil {
		return false, fmt.Errorf("test mark: character %d: %w", c, err)
	}
	test, err := m.store.IsTestAccount(ctx, ch.AccountID)
	if err != nil {
		return false, fmt.Errorf("test mark: account %d of character %d: %w", ch.AccountID, c, err)
	}
	return test, nil
}
