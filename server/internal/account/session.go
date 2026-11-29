package account

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// SessionParamSet is the parameter set of session, ticket and takeover
// lifetimes (DEC-2026-108).
const SessionParamSet = "ACCOUNT-SESSION-V1"

// SessionParams are the lifetimes of ACCOUNT-SESSION-V1, in milliseconds.
type SessionParams struct {
	SessionTTLMs  int64
	TicketTTLMs   int64
	TakeoverTTLMs int64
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

// IssuedSession is a new session token, returned to the client once.
type IssuedSession struct {
	Token       string // never logged
	TokenHash   string
	ExpiresAtMs int64
}

// SessionStore keeps sessions and the session-version cache in Redis.
// Errors mean the store is unavailable.
type SessionStore interface {
	// PutSession writes the session, makes it the account's current one and
	// caches its version; ttlMs only reclaims memory, validity is checked
	// against CreatedMs.
	PutSession(ctx context.Context, tokenHash string, rec SessionRecord, ttlMs int64) error
}

// tokenBytes is the entropy of tokens and tickets (README §6.1: not less
// than 32 bytes).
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
