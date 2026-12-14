// Takeover (P1-B10; 02_requirements/15 §2.2, UI-ACC-004).
//
// One account has one authoritative session. A login while a character of
// the account holds its online lease does not log in: it answers
// TAKEOVER_REQUIRED with a one-time takeover token and leaves the old
// session untouched. ConfirmTakeover(confirm) then revokes the old session
// (session_version + 1 by compare-and-set against the version the token
// saw, so of two devices confirming at once only one wins, README §6.3),
// has the gateway send SessionTakenOver to the old connection and close it,
// waits until the old character has left its map with its final save and
// released the lease, and only then issues the new session, so the new
// session's character selection and world entry see the latest world state.
// Cancelling only deletes the token.
//
// The 60-second combat lingering of 15 §2.2 step 4 is P4 (PK rules): in P1
// the old character leaves its map at once (port.LeaveTakeover).
package account

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// TakeoverRecord is the Redis takeover hash (persist/README.md §6.2):
// the version is the one the login saw.
type TakeoverRecord struct {
	AccountID      int64
	DeviceHash     string
	SessionVersion int64
	IssuedMs       int64
}

// IssuedTakeover is a takeover token, returned to the client once.
type IssuedTakeover struct {
	Token       string // never logged
	ExpiresAtMs int64
}

// LoginOutcome says whether a login produced a session.
type LoginOutcome int

// Login outcomes (account.proto LoginOutcome).
const (
	LoginReady LoginOutcome = iota + 1
	LoginTakeoverRequired
)

// ConnectionEnder closes this node's world connections of an account whose
// session version is below version: SessionTakenOver{reason} goes out
// first, then the connection closes; it returns once their characters have
// left their maps (final save) and released their leases, or with an error
// when that did not finish in time. Implemented by gateway.Gateway.
type ConnectionEnder interface {
	EndOlderSessions(ctx context.Context, accountID, version int64, reason pb.TakeoverReason) error
}

// ConnectionEnderFunc adapts a function, so the account service and the
// gateway (which needs the service to redeem tickets) can be wired in
// either order.
type ConnectionEnderFunc func(ctx context.Context, accountID, version int64, reason pb.TakeoverReason) error

// EndOlderSessions implements ConnectionEnder.
func (f ConnectionEnderFunc) EndOlderSessions(ctx context.Context, accountID, version int64, reason pb.TakeoverReason) error {
	return f(ctx, accountID, version, reason)
}

func takeoverExpired(detail string) error {
	return failf(pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED, "takeover_token", "%s", detail)
}

// takeoverIfOnline checks the account's online lease (README §6.2
// lease:acct): when a character is online the login gets a takeover token
// instead of a session.
func (s *Service) takeoverIfOnline(ctx context.Context, a Account, deviceHash string) (IssuedTakeover, bool, error) {
	_, online, err := s.d.Leases.AccountLease(ctx, a.ID)
	if err != nil {
		return IssuedTakeover{}, false, unavailable(err)
	}
	if !online {
		return IssuedTakeover{}, false, nil
	}
	tk, err := s.offerTakeover(ctx, a, deviceHash)
	return tk, true, err
}

// offerTakeover stores a one-time takeover confirmation for a login that
// found the account online.
func (s *Service) offerTakeover(ctx context.Context, a Account, deviceHash string) (IssuedTakeover, error) {
	tok, h, err := newToken(s.d.Random)
	if err != nil {
		return IssuedTakeover{}, err
	}
	now := s.d.Clock.Now().UnixMilli()
	rec := TakeoverRecord{AccountID: a.ID, DeviceHash: deviceHash, SessionVersion: a.SessionVersion, IssuedMs: now}
	if err := s.d.Sessions.PutTakeover(ctx, h, rec, s.cfg.Session.TakeoverTTLMs); err != nil {
		return IssuedTakeover{}, unavailable(err)
	}
	s.d.Log.Info(ctx, "login: account online, takeover required", slog.Int64("account_id", a.ID))
	return IssuedTakeover{Token: tok, ExpiresAtMs: now + s.cfg.Session.TakeoverTTLMs}, nil
}

// ConfirmTakeover confirms or cancels a takeover. The token is read from
// the request body only (DEC-2026-115) and works once: confirming and
// cancelling both consume it.
func (s *Service) ConfirmTakeover(ctx context.Context, token string, confirm bool) (IssuedSession, error) {
	if !wellFormed(token) {
		return IssuedSession{}, takeoverExpired("malformed token")
	}
	rec, ok, err := s.d.Sessions.TakeTakeover(ctx, HashKey(token))
	if err != nil {
		return IssuedSession{}, unavailable(err)
	}
	now := s.d.Clock.Now()
	if !ok || now.UnixMilli() >= rec.IssuedMs+s.cfg.Session.TakeoverTTLMs {
		return IssuedSession{}, takeoverExpired("used, cancelled or expired")
	}
	if !confirm {
		s.d.Log.Info(ctx, "takeover cancelled", slog.Int64("account_id", rec.AccountID))
		return IssuedSession{}, nil
	}
	v, err := s.d.Accounts.BumpSessionVersion(ctx, rec.AccountID, rec.SessionVersion, now)
	if errors.Is(err, ErrStaleSessionVersion) {
		return IssuedSession{}, takeoverExpired("another device confirmed first or the old session changed")
	}
	if err != nil {
		return IssuedSession{}, unavailable(err)
	}
	if err := s.supersede(ctx, rec.AccountID, v); err != nil {
		return IssuedSession{}, err
	}
	return s.takeoverSession(ctx, rec, v)
}

// takeoverSession issues the confirmed takeover's new session.
func (s *Service) takeoverSession(ctx context.Context, rec TakeoverRecord, version int64) (IssuedSession, error) {
	a, err := s.d.Accounts.AccountByID(ctx, rec.AccountID)
	if err != nil {
		return IssuedSession{}, unavailable(err)
	}
	if err := admissible(a); err != nil {
		return IssuedSession{}, err
	}
	a.SessionVersion = version
	sess, err := s.issueSession(ctx, a, rec.DeviceHash)
	if err != nil {
		return IssuedSession{}, err
	}
	s.d.Log.Info(ctx, "takeover confirmed", slog.Int64("account_id", a.ID), slog.Int64("session_version", version))
	s.d.Events.Emit(ctx, Event{Name: EventSessionAuthenticated, DedupKey: sess.TokenHash, TestMarked: s.testMark(ctx, a.ID), Fields: map[string]any{
		"auth_method": authMethodPwd, "new_account": false, "risk_result": riskAllow,
		"account_id": strconv.FormatInt(a.ID, 10),
	}})
	return sess, nil
}

// supersede follows a committed version bump that replaces the account's
// session: the old session is dropped and the gateway ends the older
// sessions' connections, waiting for their characters to leave with a
// final save. A wait that does not finish is logged; the old lease then
// lapses within net.disconnect_timeout_ms and selection answers
// AUTH_CHARACTER_SETTLING until it does.
func (s *Service) supersede(ctx context.Context, accountID, version int64) error {
	if err := s.dropSessions(ctx, accountID, version); err != nil {
		return err
	}
	s.endOlder(ctx, accountID, version)
	return nil
}

func (s *Service) endOlder(ctx context.Context, accountID, version int64) {
	err := s.d.Connections.EndOlderSessions(ctx, accountID, version, pb.TakeoverReason_TAKEOVER_REASON_OTHER_DEVICE)
	if err != nil {
		s.d.Log.Warn(ctx, "superseded connections did not finish leaving", slog.Int64("account_id", accountID),
			slog.String("error", err.Error()))
	}
}

// replaceSession makes a ready login the account's only session: when a
// previous session exists (at character selection, nothing online) its
// version is superseded first (15 §2.2: one authoritative session).
func (s *Service) replaceSession(ctx context.Context, a Account) (Account, error) {
	if _, ok, err := s.d.Sessions.CurrentSession(ctx, a.ID); err != nil {
		return a, unavailable(err)
	} else if !ok {
		return a, nil
	}
	v, err := s.bumpVersion(ctx, a.ID)
	if err != nil {
		return a, err
	}
	if err := s.supersede(ctx, a.ID, v); err != nil {
		return a, err
	}
	a.SessionVersion = v
	return a, nil
}
