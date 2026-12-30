package accountdb

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B02 performance: WalletOwnerTests reads the test mark of each wallet's
// owning account (the character's account for a character wallet) in one
// query; wallets that do not exist are absent from the result.
func TestWalletOwnerTests(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO accounts (account_id, is_test, created_at, updated_at) VALUES (1, false, now(), now()), (2, true, now(), now())`,
		`INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance, create_request_id,
			created_at, updated_at) VALUES (11, 1, 0, 'qmj', 'c11', '{}', 'c11', now(), now()),
			(12, 2, 1, 'qmj', 'c12', '{}', 'c12', now(), now())`,
		`INSERT INTO wallets (wallet_id, owner_character_id, owner_account_id, currency_id, created_at, updated_at) VALUES
			(101, 11, NULL, 'spirit_stone', now(), now()), (102, 12, NULL, 'spirit_stone', now(), now()),
			(201, NULL, 2, 'xuan_jade', now(), now())`,
	} {
		if _, err := f.Pool.Exec(ctx, q); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	got, err := s.WalletOwnerTests(ctx, []int64{101, 102, 201, 999})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]bool{101: false, 102: true, 201: true}
	if len(got) != len(want) {
		t.Fatalf("marks = %v, want %v", got, want)
	}
	for w, v := range want {
		if m, ok := got[w]; !ok || m != v {
			t.Errorf("wallet %d: mark %v (present %v), want %v", w, m, ok, v)
		}
	}
}
