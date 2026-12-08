package accountdb

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// GM test character rename (总指挥 2026-12-08): only characters of test
// accounts are listed and renamed; a rename releases the old name at once,
// claims the new one and updates the display name in one transaction.

var tRename = t0.Add(24 * time.Hour)

func renameWorld(t *testing.T) (*persisttest.Fixture, *Store) {
	t.Helper()
	f := persisttest.New(t)
	s := New(f.Pool)
	ctx := context.Background()
	newAccount(t, s, 1, "alice")
	bot := account.Account{ID: 2, AuthState: account.AuthAuthenticated, IsTest: true, CreatedAt: t0, UpdatedAt: t0}
	cred := account.Credential{ID: 1002, AccountID: 2, Method: account.MethodPwd, Identifier: "bot_x_001",
		SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: t0, UpdatedAt: t0}
	if err := s.CreateAccount(ctx, bot, cred); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id, acct int64
		slot     int
		name     string
	}{{10, 1, 0, "䶵䶶"}, {21, 2, 1, "测试甲乙丙丁"}, {20, 2, 0, "㐀㐁"}} {
		if err := s.CreateCharacter(ctx, character(c.id, c.acct, c.slot, c.name, "r"+c.name), c.name); err != nil {
			t.Fatalf("character %d: %v", c.id, err)
		}
	}
	return f, s
}

func TestTestCharactersOnlyFromTestAccounts(t *testing.T) {
	t.Parallel()
	_, s := renameWorld(t)
	got, err := s.TestCharacters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []TestCharacterRow{{AccountID: 2, AccountName: "bot_x_001", CharacterID: 20, DisplayName: "㐀㐁", IsTest: true},
		{AccountID: 2, AccountName: "bot_x_001", CharacterID: 21, DisplayName: "测试甲乙丙丁", IsTest: true}}
	if len(got) != len(want) {
		t.Fatalf("rows %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d %+v, want %+v", i, got[i], want[i])
		}
	}
}

func displayName(t *testing.T, f *persisttest.Fixture, id int64) (string, time.Time) {
	t.Helper()
	var name string
	var at time.Time
	if err := f.Pool.QueryRow(context.Background(), "SELECT display_name, updated_at FROM characters WHERE character_id = $1", id).Scan(&name, &at); err != nil {
		t.Fatal(err)
	}
	return name, at
}

func TestRenameTestCharacterInOneTransaction(t *testing.T) {
	t.Parallel()
	f, s := renameWorld(t)
	ctx := context.Background()
	if err := s.RenameTestCharacter(ctx, 20, "㐀㐁", "测试子丑寅卯", "测试子丑寅卯", tRename); err != nil {
		t.Fatal(err)
	}
	if name, at := displayName(t, f, 20); name != "测试子丑寅卯" || !at.Equal(tRename) {
		t.Errorf("display name %q at %v", name, at)
	}
	if taken, err := s.NameTaken(ctx, "㐀㐁"); err != nil || taken {
		t.Errorf("old name still held: %v %v", taken, err)
	}
	var owner int64
	var held time.Time
	var release *time.Time
	if err := f.Pool.QueryRow(ctx, "SELECT character_id, held_since, release_at FROM character_names WHERE name_norm = $1", "测试子丑寅卯").
		Scan(&owner, &held, &release); err != nil {
		t.Fatal(err)
	}
	if owner != 20 || !held.Equal(tRename) || release != nil {
		t.Errorf("new name row: owner %d held %v release %v", owner, held, release)
	}
	var rows int
	if err := f.Pool.QueryRow(ctx, "SELECT count(*) FROM character_names WHERE character_id = 20").Scan(&rows); err != nil || rows != 1 {
		t.Errorf("character 20 holds %d name rows (%v)", rows, err)
	}
}

// A formal account's character is never renamed, even when asked directly.
func TestRenameTestCharacterRefusesFormalAccount(t *testing.T) {
	t.Parallel()
	f, s := renameWorld(t)
	err := s.RenameTestCharacter(context.Background(), 10, "䶵䶶", "测试子丑寅卯", "测试子丑寅卯", tRename)
	if !errors.Is(err, ErrRenameStale) {
		t.Fatalf("err %v, want ErrRenameStale", err)
	}
	assertUnchanged(t, f, s, 10, "䶵䶶")
}

func TestRenameTestCharacterStaleName(t *testing.T) {
	t.Parallel()
	f, s := renameWorld(t)
	err := s.RenameTestCharacter(context.Background(), 20, "别的名字", "测试子丑寅卯", "测试子丑寅卯", tRename)
	if !errors.Is(err, ErrRenameStale) {
		t.Fatalf("err %v, want ErrRenameStale", err)
	}
	assertUnchanged(t, f, s, 20, "㐀㐁")
}

// The new name's uniqueness is the character_names primary key: a taken
// name rolls the whole rename back.
func TestRenameTestCharacterNameTaken(t *testing.T) {
	t.Parallel()
	f, s := renameWorld(t)
	err := s.RenameTestCharacter(context.Background(), 20, "㐀㐁", "测试甲乙丙丁", "测试甲乙丙丁", tRename)
	if !errors.Is(err, account.ErrNameTaken) {
		t.Fatalf("err %v, want ErrNameTaken", err)
	}
	if name, _ := displayName(t, f, 20); name != "㐀㐁" {
		t.Errorf("display name %q after a refused rename", name)
	}
	if taken, _ := s.NameTaken(context.Background(), "㐀㐁"); !taken {
		t.Error("old name released by a refused rename")
	}
}

func assertUnchanged(t *testing.T, f *persisttest.Fixture, s *Store, id int64, name string) {
	t.Helper()
	if got, at := displayName(t, f, id); got != name || !at.Equal(t0) {
		t.Errorf("character %d: %q at %v", id, got, at)
	}
	if taken, _ := s.NameTaken(context.Background(), name); !taken {
		t.Errorf("name %q released", name)
	}
	if taken, _ := s.NameTaken(context.Background(), "测试子丑寅卯"); taken {
		t.Error("new name claimed by a refused rename")
	}
}
