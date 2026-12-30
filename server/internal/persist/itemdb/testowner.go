package itemdb

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

// testCache keeps the test marks this transaction has read (ISS-407:
// each account at most once per transaction), by character and by
// account.
type testCache struct {
	byChar    map[int64]bool
	byAccount map[int64]bool
}

// OwnerIsTest implements instance.Store: accounts.is_test (P2-B17) of the
// place's owner — the character's account, or the account itself — read
// inside the command's transaction. An ownerless place, or a character or
// account that does not exist, is not a test owner.
func (s *Store) OwnerIsTest(ctx context.Context, p instance.Place) (bool, error) {
	switch {
	case p.OwnerChar != 0:
		return s.cachedTest(ctx, s.tests.byChar, p.OwnerChar,
			`SELECT a.is_test FROM characters c JOIN accounts a USING (account_id) WHERE c.character_id = $1`)
	case p.OwnerAccount != 0:
		return s.cachedTest(ctx, s.tests.byAccount, p.OwnerAccount,
			`SELECT is_test FROM accounts WHERE account_id = $1`)
	}
	return false, nil
}

func (s *Store) cachedTest(ctx context.Context, cache map[int64]bool, key int64, sql string) (bool, error) {
	if v, ok := cache[key]; ok {
		return v, nil
	}
	var test bool
	err := s.tx.QueryRow(ctx, sql, key).Scan(&test)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("itemdb: test mark of owner %d: %w", key, err)
	}
	cache[key] = test
	return test, nil
}
