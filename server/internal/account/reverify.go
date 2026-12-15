package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// Re-verification before deleting a character (15 §3.3 first rule;
// ISS-209, DEC-2026-159⑥): the account password again, under the login
// rate limits (the account's failure window and lockout, the device and
// IP buckets, DEC-2026-106②), for a one-time token bound to the account,
// the session version, the purpose and the character, valid for
// reverify.ttl_ms (placeholder, ISS-310). Redis keeps only the token's
// hash. A repeated request id verifies the password again and issues a
// new token: the first token is not kept in plain text anywhere, so it
// cannot be returned twice (README §6.1).

// ReverifyPurposeDelete is the one purpose of a re-verification token.
const ReverifyPurposeDelete = "DELETE_CHARACTER"

// ReverifyInput is a re-verification request. Password is never logged.
type ReverifyInput struct {
	RequestID   string
	Password    string
	Purpose     string
	CharacterID int64
	DeviceID    string
	RemoteIP    string
}

// IssuedReverify is a one-time re-verification token, returned once.
type IssuedReverify struct {
	Token       string // never logged
	ExpiresAtMs int64
}

// ReverifyRecord is the Redis re-verification hash.
type ReverifyRecord struct {
	AccountID      int64
	SessionVersion int64
	Purpose        string
	CharacterID    int64
	IssuedMs       int64
}

// ReverifyStore keeps the one-time re-verification tokens in Redis
// (persist README §6.2 reverify:<token_h>); Take reads and deletes
// atomically. Errors mean the store is unavailable.
type ReverifyStore interface {
	PutReverify(ctx context.Context, tokenHash string, rec ReverifyRecord, ttlMs int64) error
	TakeReverify(ctx context.Context, tokenHash string) (ReverifyRecord, bool, error)
}

// ReverifyIdentity checks the account password again and issues a
// one-time token for one purpose and one character.
func (s *Service) ReverifyIdentity(ctx context.Context, p Principal, in ReverifyInput) (IssuedReverify, error) {
	if err := s.deletionReady(); err != nil {
		return IssuedReverify{}, err
	}
	if !requestIDPattern.MatchString(in.RequestID) {
		return IssuedReverify{}, failf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request_id", "missing or malformed")
	}
	if in.Purpose != ReverifyPurposeDelete {
		return IssuedReverify{}, failf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "purpose", "unknown purpose")
	}
	if _, err := s.ownCharacter(ctx, p, in.CharacterID); err != nil {
		return IssuedReverify{}, err
	}
	if err := s.checkPassword(ctx, p.AccountID, in); err != nil {
		return IssuedReverify{}, err
	}
	tok, h, err := newToken(s.d.Random)
	if err != nil {
		return IssuedReverify{}, err
	}
	now := s.d.Clock.Now().UnixMilli()
	rec := ReverifyRecord{AccountID: p.AccountID, SessionVersion: p.SessionVersion, Purpose: in.Purpose,
		CharacterID: in.CharacterID, IssuedMs: now}
	if err := s.d.Reverify.PutReverify(ctx, h, rec, s.cfg.Session.ReverifyTTLMs); err != nil {
		return IssuedReverify{}, unavailable(err)
	}
	s.d.Log.Info(ctx, "identity reverified", slog.Int64("account_id", p.AccountID), slog.Int64("character_id", in.CharacterID),
		log.RequestID(in.RequestID))
	return IssuedReverify{Token: tok, ExpiresAtMs: now + s.cfg.Session.ReverifyTTLMs}, nil
}

// checkPassword verifies the account password under the login limits; a
// wrong password counts as a login failure.
func (s *Service) checkPassword(ctx context.Context, accountID int64, in ReverifyInput) error {
	cred, err := s.d.Accounts.CredentialByAccount(ctx, accountID, MethodPwd)
	if errors.Is(err, ErrNotFound) {
		return invalidCredentials()
	}
	if err != nil {
		return unavailable(err)
	}
	keys := authKeys(cred.Identifier, in.DeviceID, in.RemoteIP)
	nowMs := s.d.Clock.Now().UnixMilli()
	v, err := s.d.Limiter.CheckLogin(ctx, keys, nowMs)
	if err != nil {
		return unavailable(err)
	}
	if v != VerdictAllowed {
		return verdictError(v)
	}
	ok, err := s.check(ctx, in.Password, cred.SecretHash)
	if CodeOf(err) == pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		return err
	}
	if err != nil {
		return fmt.Errorf("account: reverify %d: %w", accountID, err)
	}
	if !ok {
		if _, ferr := s.d.Limiter.RecordLoginFailure(ctx, keys.LoginHash, s.salt(), nowMs); ferr != nil {
			return unavailable(ferr)
		}
		return invalidCredentials()
	}
	return nil
}

func reverifyRequired(detail string) error {
	return failf(pb.ErrorCode_ERROR_CODE_AUTH_REVERIFY_REQUIRED, "reverify_token", "%s", detail)
}

// takeReverify spends the token: it must exist, be unexpired, and match
// this account, session, purpose and character. It is taken (deleted)
// whatever the outcome.
func (s *Service) takeReverify(ctx context.Context, p Principal, characterID int64, token string) error {
	if !wellFormed(token) {
		return reverifyRequired("missing or malformed")
	}
	rec, ok, err := s.d.Reverify.TakeReverify(ctx, HashKey(token))
	if err != nil {
		return unavailable(err)
	}
	switch {
	case !ok:
		return reverifyRequired("used or expired")
	case s.d.Clock.Now().UnixMilli() >= rec.IssuedMs+s.cfg.Session.ReverifyTTLMs:
		return reverifyRequired("expired")
	case rec.AccountID != p.AccountID || rec.SessionVersion != p.SessionVersion:
		return reverifyRequired("another session")
	case rec.Purpose != ReverifyPurposeDelete || rec.CharacterID != characterID:
		return reverifyRequired("another purpose or character")
	}
	return nil
}
