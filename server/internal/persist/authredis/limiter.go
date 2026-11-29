// Package authredis keeps the account service's Redis state: rate-limit
// counters (P1-B03) and sessions, tickets and takeover confirmations
// (P1-B04). Every key goes through the prefix of persist/README.md §6.1;
// hashed identifiers only, never tokens, passwords or raw addresses.
package authredis

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// Store is the Redis side of the account service.
type Store struct {
	rdb    *redis.Client
	prefix string
	rate   bind.AuthRate
}

var _ account.AuthLimiter = (*Store)(nil)

// New wraps a client. prefix is shj:<env>: in services and the fixture
// prefix in tests.
func New(rdb *redis.Client, prefix string, rate bind.AuthRate) *Store {
	return &Store{rdb: rdb, prefix: prefix, rate: rate}
}

func (s *Store) key(parts ...string) string {
	k := s.prefix
	for i, p := range parts {
		if i > 0 {
			k += ":"
		}
		k += p
	}
	return k
}

// fillMs is the time an empty bucket takes to refill: window×burst÷rate,
// rounded up to the millisecond (README §6.2).
func fillMs(d bind.RateDimension) int64 {
	return (int64(d.Window)*d.Burst + d.Count - 1) / d.Count
}

func (s *Store) take(ctx context.Context, key string, d bind.RateDimension, nowMs int64) (bool, error) {
	n, err := tokenBucket.Run(ctx, s.rdb, []string{key}, nowMs, int64(d.Window), d.Count, d.Burst, fillMs(d)).Int()
	if err != nil {
		return false, fmt.Errorf("authredis: token bucket: %w", err)
	}
	return n == 1, nil
}

func member(nowMs int64, salt string) string { return strconv.FormatInt(nowMs, 10) + ":" + salt }

// CheckLogin takes an IP and a device token and checks the account lock.
func (s *Store) CheckLogin(ctx context.Context, k account.AuthKeys, nowMs int64) (account.Verdict, error) {
	if ok, err := s.take(ctx, s.key("rl", "ip", k.IPHash), s.rate.IP, nowMs); err != nil || !ok {
		return account.VerdictIPLimited, err
	}
	if ok, err := s.take(ctx, s.key("rl", "dev", k.DeviceHash), s.rate.Device, nowMs); err != nil || !ok {
		return account.VerdictDeviceLimited, err
	}
	until, err := s.rdb.Get(ctx, s.key("rl", "acct", "lock", k.LoginHash)).Int64()
	switch {
	case err == redis.Nil:
		return account.VerdictAllowed, nil
	case err != nil:
		return account.VerdictAllowed, fmt.Errorf("authredis: lock: %w", err)
	case until > nowMs:
		return account.VerdictAccountLocked, nil
	}
	return account.VerdictAllowed, nil
}

// RecordLoginFailure counts a failure in the account window and starts the
// lockout when the count is reached; it reports whether it did.
func (s *Store) RecordLoginFailure(ctx context.Context, loginHash, salt string, nowMs int64) (bool, error) {
	n, err := recordFailure.Run(ctx, s.rdb,
		[]string{s.key("rl", "acct", "fail", loginHash), s.key("rl", "acct", "lock", loginHash)},
		nowMs, int64(s.rate.AccountFailWindow), s.rate.AccountFailCount, int64(s.rate.AccountLockout), member(nowMs, salt)).Int()
	if err != nil {
		return false, fmt.Errorf("authredis: record failure: %w", err)
	}
	return n == 1, nil
}

// CheckRegister takes an IP and a device token and admits the registration
// into the per-IP hourly window.
func (s *Store) CheckRegister(ctx context.Context, k account.AuthKeys, salt string, nowMs int64) (account.Verdict, error) {
	if ok, err := s.take(ctx, s.key("rl", "ip", k.IPHash), s.rate.IP, nowMs); err != nil || !ok {
		return account.VerdictIPLimited, err
	}
	if ok, err := s.take(ctx, s.key("rl", "dev", k.DeviceHash), s.rate.Device, nowMs); err != nil || !ok {
		return account.VerdictDeviceLimited, err
	}
	n, err := slidingAdmit.Run(ctx, s.rdb, []string{s.key("rl", "ip", "reg", k.IPHash)},
		nowMs, int64(s.rate.IPRegisterWindow), s.rate.IPRegisterCount, member(nowMs, salt)).Int()
	if err != nil {
		return account.VerdictAllowed, fmt.Errorf("authredis: register window: %w", err)
	}
	if n != 1 {
		return account.VerdictRegisterIPLimited, nil
	}
	return account.VerdictAllowed, nil
}
