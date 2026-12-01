package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// Bot account names carry the fixed prefix and satisfy the ISS-150 policy
// (4–20 chars of [a-z0-9_]); character names are 2–8 Han characters with
// the fixed bot prefix (names table: HAN only, no punctuation).
func TestBotNames(t *testing.T) {
	acct := regexp.MustCompile(`^[a-z0-9_]{4,20}$`)
	han := regexp.MustCompile(`^\p{Han}{2,8}$`)
	seen := map[string]bool{}
	for i := 0; i < 5000; i++ {
		a := accountName("k3x9", i)
		if !strings.HasPrefix(a, botAccountPrefix) || !acct.MatchString(a) {
			t.Fatalf("account name %q", a)
		}
		c := characterName(uint64(i) * 7919)
		if !strings.HasPrefix(c, botCharacterPrefix) || !han.MatchString(c) || utf8.RuneCountInString(c) > 8 {
			t.Fatalf("character name %q", c)
		}
		if seen[c] {
			t.Fatalf("character name %q repeats", c)
		}
		seen[c] = true
	}
	if !isBotAccount("bot_k3x9_12") || isBotAccount("player1") {
		t.Fatal("isBotAccount")
	}
}

// The pool file persists registered bot accounts so later runs log in
// instead of registering again (registration is limited per IP per hour).
// It is written with 0600 permissions and survives a reload.
func TestPoolRoundTrip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "accounts.json")
	p, err := loadPool(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Accounts) != 0 {
		t.Fatalf("new pool has %d accounts", len(p.Accounts))
	}
	p.add(poolAccount{Name: "bot_a_1", Password: "pw-1-xxxxxxxx", CharacterID: "11"})
	p.add(poolAccount{Name: "bot_a_2", Password: "pw-2-xxxxxxxx", CharacterID: "21"})
	p.add(poolAccount{Name: "bot_a_3", Password: "pw-3-xxxxxxxx"}) // registration never finished
	p.add(poolAccount{Name: "bot_a_1", Password: "pw-1-xxxxxxxx", CharacterID: "12"})
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("pool file mode %v, want 0600", fi.Mode().Perm())
	}
	q, err := loadPool(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Accounts) != 3 || q.Accounts[0].CharacterID != "12" || q.Accounts[1].Name != "bot_a_2" {
		t.Fatalf("reloaded pool = %+v", q.Accounts)
	}
	got := q.take(1, map[string]bool{"bot_a_1": true})
	if len(got) != 1 || got[0].Name != "bot_a_2" {
		t.Fatalf("take skipping busy = %+v", got)
	}
	// Only accounts that got their character are ready to use.
	if got := q.take(5, nil); len(got) != 2 {
		t.Fatalf("take(5) = %+v, want the two ready accounts", got)
	}
}

// Two processes share the pool file (provision in the background, a run
// or the tests): a save merges with what is on disk instead of dropping
// the other process's accounts.
func TestPoolSaveMerges(t *testing.T) {
	file := filepath.Join(t.TempDir(), "accounts.json")
	a, _ := loadPool(file)
	b, _ := loadPool(file)
	a.add(poolAccount{Name: "bot_a_1", Password: "p1-xxxxxxxx", CharacterID: "1"})
	b.add(poolAccount{Name: "bot_b_1", Password: "p2-xxxxxxxx", CharacterID: "2"})
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	if err := b.save(); err != nil {
		t.Fatal(err)
	}
	c, _ := loadPool(file)
	if len(c.Accounts) != 2 {
		t.Fatalf("merged pool = %+v, want both accounts", c.Accounts)
	}
}

// Passwords are random, long enough for the policy (8–64 printable ASCII)
// and differ between accounts.
func TestNewPassword(t *testing.T) {
	a, b := newPassword(), newPassword()
	if a == b || len(a) < 16 || len(a) > 64 {
		t.Fatalf("passwords %q %q", a, b)
	}
	for _, r := range a {
		if r < 0x21 || r > 0x7e {
			t.Fatalf("password has %q", r)
		}
	}
}
