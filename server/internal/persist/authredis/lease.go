package authredis

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

var _ account.LeaseReader = (*Store)(nil)

func (s *Store) charLeaseKey(characterID int64) string {
	return s.key("lease", "char", strconv.FormatInt(characterID, 10))
}

// CharacterLease reads lease:char:<id>; ok is false when nobody holds it.
func (s *Store) CharacterLease(ctx context.Context, characterID int64) (string, bool, error) {
	v, err := s.rdb.Get(ctx, s.charLeaseKey(characterID)).Result()
	if err == redis.Nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("authredis: lease: %w", err)
	}
	return v, true, nil
}
