package authredis

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

var _ account.SessionStore = (*Store)(nil)

func (s *Store) sessKey(tokenHash string) string { return s.key("sess", tokenHash) }
func (s *Store) acctSessKey(accountID int64) string {
	return s.key("acct", strconv.FormatInt(accountID, 10), "sess")
}
func (s *Store) svKey(accountID int64) string {
	return s.key("acct", strconv.FormatInt(accountID, 10), "sv")
}

// PutSession writes sess:<h>, acct:<id>:sess and acct:<id>:sv in one
// transaction.
func (s *Store) PutSession(ctx context.Context, tokenHash string, rec account.SessionRecord, ttlMs int64) error {
	_, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		k := s.sessKey(tokenHash)
		p.HSet(ctx, k, "account_id", rec.AccountID, "session_version", rec.SessionVersion,
			"device_h", rec.DeviceHash, "created_ms", rec.CreatedMs)
		p.PExpire(ctx, k, msDuration(ttlMs))
		p.Set(ctx, s.acctSessKey(rec.AccountID), tokenHash, msDuration(ttlMs))
		p.Set(ctx, s.svKey(rec.AccountID), rec.SessionVersion, msDuration(ttlMs))
		return nil
	})
	if err != nil {
		return fmt.Errorf("authredis: put session: %w", err)
	}
	return nil
}

func msDuration(ms int64) time.Duration { return time.Duration(ms) * time.Millisecond }
