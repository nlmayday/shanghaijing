package account

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// SessionParamSet is the parameter set of session, ticket and takeover
// lifetimes (DEC-2026-108).
const SessionParamSet = "ACCOUNT-SESSION-V1"

// SessionParams are the lifetimes of ACCOUNT-SESSION-V1, in milliseconds.
type SessionParams struct {
	SessionTTLMs  int64
	TicketTTLMs   int64
	TakeoverTTLMs int64
	// ReverifyTTLMs is the re-verification token lifetime (reverify.ttl_ms,
	// P2-B16; placeholder, ISS-310). Required only where deletion is
	// assembled.
	ReverifyTTLMs int64
}

// BindSessionParams reads ACCOUNT-SESSION-V1 from the loaded configuration.
func BindSessionParams(src bind.Source) (SessionParams, error) {
	r := bind.Resolver{Src: src}
	var out SessionParams
	var err error
	read := func(key string, dst *int64) {
		if err != nil {
			return
		}
		*dst, err = r.Millis("param:" + SessionParamSet + "/" + key)
	}
	read("session.ttl_ms", &out.SessionTTLMs)
	read("ticket.ttl_ms", &out.TicketTTLMs)
	read("takeover.ttl_ms", &out.TakeoverTTLMs)
	read("reverify.ttl_ms", &out.ReverifyTTLMs)
	if err != nil {
		return SessionParams{}, fmt.Errorf("account: %s: %w", SessionParamSet, err)
	}
	return out, out.Validate()
}

// Validate rejects non-positive lifetimes.
func (p SessionParams) Validate() error {
	if p.SessionTTLMs <= 0 || p.TicketTTLMs <= 0 || p.TakeoverTTLMs <= 0 {
		return fmt.Errorf("account: bad session params %+v", p)
	}
	return nil
}

// SessionRecord is the Redis session hash (persist/README.md §6.2).
type SessionRecord struct {
	AccountID      int64
	SessionVersion int64
	DeviceHash     string
	CreatedMs      int64
}

// TicketRecord is the Redis connection-ticket hash.
type TicketRecord struct {
	AccountID      int64
	CharacterID    int64
	SessionVersion int64
	TokenHash      string
	IssuedMs       int64
}

// IssuedSession is a new session token, returned to the client once.
type IssuedSession struct {
	Token       string // never logged
	TokenHash   string
	ExpiresAtMs int64
}

// IssuedTicket is a new one-time connection ticket.
type IssuedTicket struct {
	Ticket      string // never logged
	ExpiresAtMs int64
}

// Principal is the account behind a valid session token.
type Principal struct {
	AccountID      int64
	SessionVersion int64
	TokenHash      string
}

// TicketClaims is what a redeemed ticket proves (P1-B07 handshake).
type TicketClaims struct {
	AccountID      int64
	CharacterID    int64
	SessionVersion int64
}

// SessionStore keeps sessions, tickets and the session-version cache in
// Redis (persist/README.md §6). Errors mean the store is unavailable.
// TTLs only reclaim memory: validity is checked against the recorded
// creation time, so fake clocks behave.
type SessionStore interface {
	PutSession(ctx context.Context, tokenHash string, rec SessionRecord, ttlMs int64) error
	GetSession(ctx context.Context, tokenHash string) (SessionRecord, bool, error)
	DeleteSession(ctx context.Context, tokenHash string, accountID int64) error
	CurrentSession(ctx context.Context, accountID int64) (string, bool, error)
	CachedSessionVersion(ctx context.Context, accountID int64) (int64, bool, error)
	SetSessionVersion(ctx context.Context, accountID, version, ttlMs int64) error
	PutTicket(ctx context.Context, ticketHash string, rec TicketRecord, ttlMs int64) error
	TakeTicket(ctx context.Context, ticketHash string) (TicketRecord, bool, error)
	// PutTakeover and TakeTakeover keep the one-time takeover
	// confirmations (README §6.2 takeover:<takeover_h>); Take reads and
	// deletes atomically.
	PutTakeover(ctx context.Context, takeoverHash string, rec TakeoverRecord, ttlMs int64) error
	TakeTakeover(ctx context.Context, takeoverHash string) (TakeoverRecord, bool, error)
}

// tokenBytes is the entropy of tokens and tickets (README §6.1: not less
// than 32 bytes, from a cryptographically secure source).
const tokenBytes = 32

var tokenEncoding = base64.RawURLEncoding

func newToken(random io.Reader) (string, string, error) {
	b := make([]byte, tokenBytes)
	if _, err := io.ReadFull(random, b); err != nil {
		return "", "", fmt.Errorf("account: token: %w", err)
	}
	tok := tokenEncoding.EncodeToString(b)
	return tok, HashKey(tok), nil
}

func wellFormed(tok string) bool {
	b, err := tokenEncoding.DecodeString(tok)
	return err == nil && len(b) == tokenBytes
}

// issueSession creates a session bound to the account's current version.
func (s *Service) issueSession(ctx context.Context, a Account, deviceHash string) (IssuedSession, error) {
	tok, h, err := newToken(s.d.Random)
	if err != nil {
		return IssuedSession{}, err
	}
	now := s.d.Clock.Now().UnixMilli()
	rec := SessionRecord{AccountID: a.ID, SessionVersion: a.SessionVersion, DeviceHash: deviceHash, CreatedMs: now}
	if err := s.d.Sessions.PutSession(ctx, h, rec, s.cfg.Session.SessionTTLMs); err != nil {
		return IssuedSession{}, unavailable(err)
	}
	return IssuedSession{Token: tok, TokenHash: h, ExpiresAtMs: now + s.cfg.Session.SessionTTLMs}, nil
}

func sessionInvalid(detail string) error {
	return failf(pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID, "", "%s", detail)
}

func sessionRevoked() error {
	return failf(pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED, "", "session version changed")
}

// currentVersion reads the cached session version, reloading it from
// PostgreSQL on a miss (the cache is not the source of truth).
func (s *Service) currentVersion(ctx context.Context, accountID int64) (int64, error) {
	v, ok, err := s.d.Sessions.CachedSessionVersion(ctx, accountID)
	if err != nil {
		return 0, unavailable(err)
	}
	if ok {
		return v, nil
	}
	a, err := s.d.Accounts.AccountByID(ctx, accountID)
	if err != nil {
		return 0, unavailable(err)
	}
	if err := s.d.Sessions.SetSessionVersion(ctx, accountID, a.SessionVersion, s.cfg.Session.SessionTTLMs); err != nil {
		return 0, unavailable(err)
	}
	return a.SessionVersion, nil
}

// checkSession validates the session behind tokenHash.
func (s *Service) checkSession(ctx context.Context, tokenHash string) (SessionRecord, error) {
	rec, ok, err := s.d.Sessions.GetSession(ctx, tokenHash)
	if err != nil {
		return rec, unavailable(err)
	}
	if !ok || s.d.Clock.Now().UnixMilli() >= rec.CreatedMs+s.cfg.Session.SessionTTLMs {
		return rec, sessionInvalid("no such session or expired")
	}
	v, err := s.currentVersion(ctx, rec.AccountID)
	if err != nil {
		return rec, err
	}
	if v != rec.SessionVersion {
		return rec, sessionRevoked()
	}
	return rec, nil
}

// Authenticate resolves a session token (Authorization: Bearer) to its
// account.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if !wellFormed(token) {
		return Principal{}, sessionInvalid("malformed token")
	}
	h := HashKey(token)
	rec, err := s.checkSession(ctx, h)
	if err != nil {
		return Principal{}, err
	}
	return Principal{AccountID: rec.AccountID, SessionVersion: rec.SessionVersion, TokenHash: h}, nil
}

// IssueTicket signs a one-time connection ticket for one of the session's
// characters (P1-B04; selection rules are P1-B06).
func (s *Service) IssueTicket(ctx context.Context, p Principal, characterID int64) (IssuedTicket, error) {
	c, err := s.d.Characters.CharacterByID(ctx, characterID)
	if errors.Is(err, ErrNotFound) || (err == nil && (c.AccountID != p.AccountID || c.Lifecycle != LifecycleActive)) {
		return IssuedTicket{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "character_id", "not a character of this account")
	}
	if err != nil {
		return IssuedTicket{}, unavailable(err)
	}
	tkt, h, err := newToken(s.d.Random)
	if err != nil {
		return IssuedTicket{}, err
	}
	now := s.d.Clock.Now().UnixMilli()
	rec := TicketRecord{AccountID: p.AccountID, CharacterID: characterID, SessionVersion: p.SessionVersion,
		TokenHash: p.TokenHash, IssuedMs: now}
	if err := s.d.Sessions.PutTicket(ctx, h, rec, s.cfg.Session.TicketTTLMs); err != nil {
		return IssuedTicket{}, unavailable(err)
	}
	return IssuedTicket{Ticket: tkt, ExpiresAtMs: now + s.cfg.Session.TicketTTLMs}, nil
}

func ticketErr(code pb.ErrorCode, detail string) error {
	return failf(code, "connection_ticket", "%s", detail)
}

// RedeemTicket consumes a connection ticket: it works once, before its
// expiry, while the session that asked for it is still valid.
func (s *Service) RedeemTicket(ctx context.Context, ticket string) (TicketClaims, error) {
	if ticket == "" {
		return TicketClaims{}, ticketErr(pb.ErrorCode_ERROR_CODE_AUTH_TICKET_MISSING, "no ticket")
	}
	if !wellFormed(ticket) {
		return TicketClaims{}, ticketErr(pb.ErrorCode_ERROR_CODE_AUTH_TICKET_INVALID, "malformed ticket")
	}
	rec, ok, err := s.d.Sessions.TakeTicket(ctx, HashKey(ticket))
	if err != nil {
		return TicketClaims{}, unavailable(err)
	}
	if !ok {
		return TicketClaims{}, ticketErr(pb.ErrorCode_ERROR_CODE_AUTH_TICKET_USED, "used or expired")
	}
	if s.d.Clock.Now().UnixMilli() >= rec.IssuedMs+s.cfg.Session.TicketTTLMs {
		return TicketClaims{}, ticketErr(pb.ErrorCode_ERROR_CODE_AUTH_TICKET_EXPIRED, "expired")
	}
	sess, err := s.checkSession(ctx, rec.TokenHash)
	if err != nil {
		return TicketClaims{}, err
	}
	if sess.AccountID != rec.AccountID || sess.SessionVersion != rec.SessionVersion {
		return TicketClaims{}, sessionRevoked()
	}
	return TicketClaims{AccountID: rec.AccountID, CharacterID: rec.CharacterID, SessionVersion: rec.SessionVersion}, nil
}

// Logout ends the session: the session version goes up (README §5.2) and
// the session is deleted, so unused tickets die with it. An already
// invalid token is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	p, err := s.Authenticate(ctx, token)
	if err != nil {
		if CodeOf(err) == pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
			return err
		}
		return nil
	}
	return s.Revoke(ctx, p.AccountID)
}

// maxRevokeAttempts bounds the compare-and-set retries of Revoke against
// concurrent revocations (not a gameplay value).
const maxRevokeAttempts = 3

// Revoke invalidates every token and ticket of the account: PostgreSQL's
// session_version is incremented first, then the cache is refreshed and
// the current session deleted. Even if the Redis steps fail the version
// mismatch rejects old tokens once the cache expires or is reloaded.
func (s *Service) Revoke(ctx context.Context, accountID int64) error {
	v, err := s.bumpVersion(ctx, accountID)
	if err != nil {
		return err
	}
	if err := s.dropSessions(ctx, accountID, v); err != nil {
		return err
	}
	s.d.Log.Info(ctx, "account sessions revoked", slog.Int64("account_id", accountID), slog.Int64("session_version", v))
	return nil
}

// bumpVersion increments accounts.session_version by compare-and-set,
// retrying against concurrent revocations; it returns the new version.
func (s *Service) bumpVersion(ctx context.Context, accountID int64) (int64, error) {
	var v int64
	var err error
	for range maxRevokeAttempts {
		a, aerr := s.d.Accounts.AccountByID(ctx, accountID)
		if aerr != nil {
			return 0, unavailable(aerr)
		}
		v, err = s.d.Accounts.BumpSessionVersion(ctx, accountID, a.SessionVersion, s.d.Clock.Now())
		if !errors.Is(err, ErrStaleSessionVersion) {
			break
		}
	}
	if err != nil {
		return 0, unavailable(err)
	}
	return v, nil
}

// dropSessions follows a committed version bump: the cache gets the new
// version and the account's current session is deleted.
func (s *Service) dropSessions(ctx context.Context, accountID, version int64) error {
	if err := s.d.Sessions.SetSessionVersion(ctx, accountID, version, s.cfg.Session.SessionTTLMs); err != nil {
		return unavailable(err)
	}
	h, ok, err := s.d.Sessions.CurrentSession(ctx, accountID)
	if err != nil {
		return unavailable(err)
	}
	if ok {
		if err := s.d.Sessions.DeleteSession(ctx, h, accountID); err != nil {
			return unavailable(err)
		}
	}
	return nil
}
