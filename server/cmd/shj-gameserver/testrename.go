package main

import (
	"context"
	"errors"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// renameDB is the account store side of the GM test character rename.
type renameDB interface {
	TestCharacters(ctx context.Context) ([]accountdb.TestCharacterRow, error)
	NameTaken(ctx context.Context, nameNorm string) (bool, error)
	RenameTestCharacter(ctx context.Context, characterID int64, oldName, newName, newKey string, at time.Time) error
}

// testRenameFor returns the RenameTestCharacters hook for dev and test
// environments and nil for staging and production (总指挥 2026-12-08, like
// bot provisioning).
func testRenameFor(env account.Environment, rules gmapi.TestRenameRules, db renameDB, leases gmapi.CharacterLeases,
	names account.NameRules) *gmapi.TestRenameConfig {
	if env.Formal() {
		return nil
	}
	return &gmapi.TestRenameConfig{Rules: rules, Store: renameStore{db: db}, Leases: leases, Names: nameRules{rules: names}}
}

// renameStore maps the account store rows and refusals to gmapi's.
type renameStore struct{ db renameDB }

func (s renameStore) TestCharacters(ctx context.Context) ([]gmapi.TestCharacter, error) {
	rows, err := s.db.TestCharacters(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]gmapi.TestCharacter, len(rows))
	for i, r := range rows {
		out[i] = gmapi.TestCharacter{AccountID: r.AccountID, AccountName: r.AccountName, CharacterID: r.CharacterID,
			DisplayName: r.DisplayName, IsTest: r.IsTest}
	}
	return out, nil
}

func (s renameStore) NameTaken(ctx context.Context, key string) (bool, error) {
	return s.db.NameTaken(ctx, key)
}

func (s renameStore) RenameTestCharacter(ctx context.Context, r gmapi.TestRename, at time.Time) error {
	err := s.db.RenameTestCharacter(ctx, r.CharacterID, r.OldName, r.NewName, r.NewNameKey, at)
	switch {
	case errors.Is(err, accountdb.ErrRenameStale):
		return gmapi.ErrRenameStale
	case errors.Is(err, account.ErrNameTaken):
		return gmapi.ErrRenameNameTaken
	}
	return err
}

// nameRules re-expresses account/names refusals as port errors with the
// same code.
type nameRules struct{ rules account.NameRules }

func (n nameRules) NormalizeName(name string) (string, error) {
	key, err := n.rules.NormalizeName(name)
	var ae *account.Error
	if errors.As(err, &ae) {
		return "", port.Errorf(ae.Code, "%s: %s", ae.Field, ae.Detail)
	}
	return key, err
}
