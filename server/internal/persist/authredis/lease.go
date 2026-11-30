package authredis

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

var _ account.LeaseReader = (*Store)(nil)

func (s *Store) charLeaseKey(characterID int64) string {
	return s.key("lease", "char", strconv.FormatInt(characterID, 10))
}

func (s *Store) acctLeaseKey(accountID int64) string {
	return s.key("lease", "acct", strconv.FormatInt(accountID, 10))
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

// AccountLease reads lease:acct:<id>, the account's online character;
// ok is false when none is held.
func (s *Store) AccountLease(ctx context.Context, accountID int64) (int64, bool, error) {
	v, err := s.rdb.Get(ctx, s.acctLeaseKey(accountID)).Int64()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("authredis: account lease: %w", err)
	}
	return v, true, nil
}

// AcquireLease takes the character's online lease for holder (README §6.2:
// SET NX PX) and sets lease:acct:<account_id> to the character with the
// same TTL. acquired is false when another holder has it.
func (s *Store) AcquireLease(ctx context.Context, characterID, accountID int64, holder string, ttl time.Duration) (bool, error) {
	ok, err := leaseAcquire.Run(ctx, s.rdb, []string{s.charLeaseKey(characterID), s.acctLeaseKey(accountID)},
		holder, strconv.FormatInt(characterID, 10), ttl.Milliseconds()).Int()
	if err != nil {
		return false, fmt.Errorf("authredis: acquire lease: %w", err)
	}
	return ok == 1, nil
}

// RenewLease extends the lease when holder still has it; a lease lost with
// Redis is taken again with SET NX under the same holder (README §6.4).
// held is false when another holder has it.
func (s *Store) RenewLease(ctx context.Context, characterID, accountID int64, holder string, ttl time.Duration) (bool, error) {
	ok, err := leaseRenew.Run(ctx, s.rdb, []string{s.charLeaseKey(characterID), s.acctLeaseKey(accountID)},
		holder, strconv.FormatInt(characterID, 10), ttl.Milliseconds()).Int()
	if err != nil {
		return false, fmt.Errorf("authredis: renew lease: %w", err)
	}
	return ok == 1, nil
}

// ReleaseLease deletes the lease only when holder has it, and the account
// key only when it still names this character.
func (s *Store) ReleaseLease(ctx context.Context, characterID, accountID int64, holder string) error {
	err := leaseRelease.Run(ctx, s.rdb, []string{s.charLeaseKey(characterID), s.acctLeaseKey(accountID)},
		holder, strconv.FormatInt(characterID, 10)).Err()
	if err != nil {
		return fmt.Errorf("authredis: release lease: %w", err)
	}
	return nil
}

// Lease scripts: KEYS[1] lease:char:<id>, KEYS[2] lease:acct:<account_id>;
// ARGV[1] holder, ARGV[2] character id, ARGV[3] ttl ms.
var leaseAcquire = redis.NewScript(`
if redis.call('SET', KEYS[1], ARGV[1], 'NX', 'PX', ARGV[3]) then
  redis.call('SET', KEYS[2], ARGV[2], 'PX', ARGV[3])
  return 1
end
return 0
`)

var leaseRenew = redis.NewScript(`
local v = redis.call('GET', KEYS[1])
if v == false then
  redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[3])
elseif v ~= ARGV[1] then
  return 0
else
  redis.call('PEXPIRE', KEYS[1], ARGV[3])
end
redis.call('SET', KEYS[2], ARGV[2], 'PX', ARGV[3])
return 1
`)

var leaseRelease = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  redis.call('DEL', KEYS[1])
  if redis.call('GET', KEYS[2]) == ARGV[2] then
    redis.call('DEL', KEYS[2])
  end
  return 1
end
return 0
`)
