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
func (s *Store) ticketKey(ticketHash string) string { return s.key("tkt", ticketHash) }

func msDuration(ms int64) time.Duration { return time.Duration(ms) * time.Millisecond }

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

type fieldReader struct {
	m   map[string]string
	err error
}

func (f *fieldReader) int(k string) int64 {
	if f.err != nil {
		return 0
	}
	v, err := strconv.ParseInt(f.m[k], 10, 64)
	if err != nil {
		f.err = fmt.Errorf("authredis: field %s: %w", k, err)
	}
	return v
}

// GetSession reads sess:<h>; ok is false when it does not exist.
func (s *Store) GetSession(ctx context.Context, tokenHash string) (account.SessionRecord, bool, error) {
	m, err := s.rdb.HGetAll(ctx, s.sessKey(tokenHash)).Result()
	if err != nil {
		return account.SessionRecord{}, false, fmt.Errorf("authredis: get session: %w", err)
	}
	if len(m) == 0 {
		return account.SessionRecord{}, false, nil
	}
	f := &fieldReader{m: m}
	rec := account.SessionRecord{AccountID: f.int("account_id"), SessionVersion: f.int("session_version"),
		DeviceHash: m["device_h"], CreatedMs: f.int("created_ms")}
	return rec, f.err == nil, f.err
}

// deleteSession removes sess:<h> and clears acct:<id>:sess only when it
// still names that session.
var deleteSession = redis.NewScript(`
redis.call('DEL', KEYS[1])
if redis.call('GET', KEYS[2]) == ARGV[1] then
  redis.call('DEL', KEYS[2])
end
return 1
`)

// DeleteSession removes a session.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string, accountID int64) error {
	if err := deleteSession.Run(ctx, s.rdb, []string{s.sessKey(tokenHash), s.acctSessKey(accountID)}, tokenHash).Err(); err != nil {
		return fmt.Errorf("authredis: delete session: %w", err)
	}
	return nil
}

// CurrentSession returns the account's current session hash, if any.
func (s *Store) CurrentSession(ctx context.Context, accountID int64) (string, bool, error) {
	h, err := s.rdb.Get(ctx, s.acctSessKey(accountID)).Result()
	if err == redis.Nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("authredis: current session: %w", err)
	}
	return h, true, nil
}

// CachedSessionVersion reads acct:<id>:sv; ok is false on a cache miss.
func (s *Store) CachedSessionVersion(ctx context.Context, accountID int64) (int64, bool, error) {
	v, err := s.rdb.Get(ctx, s.svKey(accountID)).Int64()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("authredis: session version: %w", err)
	}
	return v, true, nil
}

// SetSessionVersion refreshes acct:<id>:sv after PostgreSQL committed it.
func (s *Store) SetSessionVersion(ctx context.Context, accountID, version, ttlMs int64) error {
	if err := s.rdb.Set(ctx, s.svKey(accountID), version, msDuration(ttlMs)).Err(); err != nil {
		return fmt.Errorf("authredis: set session version: %w", err)
	}
	return nil
}

// PutTicket writes tkt:<h>.
func (s *Store) PutTicket(ctx context.Context, ticketHash string, rec account.TicketRecord, ttlMs int64) error {
	_, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		k := s.ticketKey(ticketHash)
		p.HSet(ctx, k, "account_id", rec.AccountID, "character_id", rec.CharacterID,
			"session_version", rec.SessionVersion, "token_h", rec.TokenHash, "issued_ms", rec.IssuedMs)
		p.PExpire(ctx, k, msDuration(ttlMs))
		return nil
	})
	if err != nil {
		return fmt.Errorf("authredis: put ticket: %w", err)
	}
	return nil
}

// takeHash reads and deletes a hash atomically (one-time records).
var takeHash = redis.NewScript(`
local v = redis.call('HGETALL', KEYS[1])
redis.call('DEL', KEYS[1])
return v
`)

// TakeTicket reads and deletes tkt:<h> atomically; ok is false when it was
// already used or expired.
func (s *Store) TakeTicket(ctx context.Context, ticketHash string) (account.TicketRecord, bool, error) {
	raw, err := takeHash.Run(ctx, s.rdb, []string{s.ticketKey(ticketHash)}).StringSlice()
	if err != nil {
		return account.TicketRecord{}, false, fmt.Errorf("authredis: take ticket: %w", err)
	}
	if len(raw) == 0 {
		return account.TicketRecord{}, false, nil
	}
	m := make(map[string]string, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		m[raw[i]] = raw[i+1]
	}
	f := &fieldReader{m: m}
	rec := account.TicketRecord{AccountID: f.int("account_id"), CharacterID: f.int("character_id"),
		SessionVersion: f.int("session_version"), TokenHash: m["token_h"], IssuedMs: f.int("issued_ms")}
	return rec, f.err == nil, f.err
}

func (s *Store) takeoverKey(takeoverHash string) string { return s.key("takeover", takeoverHash) }

// PutTakeover writes takeover:<h> (README §6.2).
func (s *Store) PutTakeover(ctx context.Context, takeoverHash string, rec account.TakeoverRecord, ttlMs int64) error {
	_, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		k := s.takeoverKey(takeoverHash)
		p.HSet(ctx, k, "account_id", rec.AccountID, "device_h", rec.DeviceHash,
			"session_version", rec.SessionVersion, "issued_ms", rec.IssuedMs)
		p.PExpire(ctx, k, msDuration(ttlMs))
		return nil
	})
	if err != nil {
		return fmt.Errorf("authredis: put takeover: %w", err)
	}
	return nil
}

// TakeTakeover reads and deletes takeover:<h> atomically (confirm and
// cancel both consume it); ok is false when it was used or expired.
func (s *Store) TakeTakeover(ctx context.Context, takeoverHash string) (account.TakeoverRecord, bool, error) {
	raw, err := takeHash.Run(ctx, s.rdb, []string{s.takeoverKey(takeoverHash)}).StringSlice()
	if err != nil {
		return account.TakeoverRecord{}, false, fmt.Errorf("authredis: take takeover: %w", err)
	}
	if len(raw) == 0 {
		return account.TakeoverRecord{}, false, nil
	}
	m := make(map[string]string, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		m[raw[i]] = raw[i+1]
	}
	f := &fieldReader{m: m}
	rec := account.TakeoverRecord{AccountID: f.int("account_id"), DeviceHash: m["device_h"],
		SessionVersion: f.int("session_version"), IssuedMs: f.int("issued_ms")}
	return rec, f.err == nil, f.err
}
