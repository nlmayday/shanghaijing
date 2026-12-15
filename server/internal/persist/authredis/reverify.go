package authredis

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

var _ account.ReverifyStore = (*Store)(nil)

func (s *Store) reverifyKey(tokenHash string) string { return s.key("reverify", tokenHash) }

// PutReverify writes reverify:<h> (README §6.2; P2-B16): the one-time
// re-verification token, bound to the account, the session version, the
// purpose and the character. The token itself never reaches Redis.
func (s *Store) PutReverify(ctx context.Context, tokenHash string, rec account.ReverifyRecord, ttlMs int64) error {
	_, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		k := s.reverifyKey(tokenHash)
		p.HSet(ctx, k, "account_id", rec.AccountID, "session_version", rec.SessionVersion, "purpose", rec.Purpose,
			"character_id", rec.CharacterID, "issued_ms", rec.IssuedMs)
		p.PExpire(ctx, k, msDuration(ttlMs))
		return nil
	})
	if err != nil {
		return fmt.Errorf("authredis: put reverify: %w", err)
	}
	return nil
}

// TakeReverify reads and deletes reverify:<h> atomically; ok is false when
// it was used or expired.
func (s *Store) TakeReverify(ctx context.Context, tokenHash string) (account.ReverifyRecord, bool, error) {
	raw, err := takeHash.Run(ctx, s.rdb, []string{s.reverifyKey(tokenHash)}).StringSlice()
	if err != nil {
		return account.ReverifyRecord{}, false, fmt.Errorf("authredis: take reverify: %w", err)
	}
	if len(raw) == 0 {
		return account.ReverifyRecord{}, false, nil
	}
	m := make(map[string]string, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		m[raw[i]] = raw[i+1]
	}
	f := &fieldReader{m: m}
	rec := account.ReverifyRecord{AccountID: f.int("account_id"), SessionVersion: f.int("session_version"),
		Purpose: m["purpose"], CharacterID: f.int("character_id"), IssuedMs: f.int("issued_ms")}
	return rec, f.err == nil, f.err
}
