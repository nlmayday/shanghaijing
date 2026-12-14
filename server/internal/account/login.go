package account

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Verdict is the outcome of an authentication rate check.
type Verdict int

// Rate-check verdicts (DEC-2026-106②): limiting only, never a penalty.
const (
	VerdictAllowed Verdict = iota
	VerdictIPLimited
	VerdictDeviceLimited
	VerdictAccountLocked
	VerdictRegisterIPLimited
)

// AuthKeys are the hashed rate-limit dimensions of one request
// (persist/README.md §6.2: identifiers never appear in plain text).
type AuthKeys struct {
	LoginHash  string
	DeviceHash string
	IPHash     string
}

// AuthLimiter keeps the account, device and IP counters
// (ACCOUNT-AUTH-RATE-V1). Any error means the store is unavailable and the
// request must fail closed.
type AuthLimiter interface {
	CheckLogin(ctx context.Context, k AuthKeys, nowMs int64) (Verdict, error)
	RecordLoginFailure(ctx context.Context, loginHash, salt string, nowMs int64) (bool, error)
	CheckRegister(ctx context.Context, k AuthKeys, salt string, nowMs int64) (Verdict, error)
}

// HashKey is the lower-case hex SHA-256 used for every Redis key part
// derived from a client value.
func HashKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func authKeys(identifier, deviceID, ip string) AuthKeys {
	return AuthKeys{LoginHash: HashKey(MethodPwd, identifier), DeviceHash: HashKey(deviceID), IPHash: HashKey(ip)}
}

func verdictError(v Verdict) error {
	switch v {
	case VerdictIPLimited:
		return failf(pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED, "", "ip rate limited")
	case VerdictDeviceLimited:
		return failf(pb.ErrorCode_ERROR_CODE_AUTH_DEVICE_RATE_LIMITED, "", "device rate limited")
	case VerdictAccountLocked:
		return failf(pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_LOCKED, "", "account locked after failures")
	case VerdictRegisterIPLimited:
		return failf(pb.ErrorCode_ERROR_CODE_AUTH_REGISTER_IP_RATE_LIMITED, "", "register ip rate limited")
	}
	return nil
}

func unavailable(err error) error {
	return &Error{Code: pb.ErrorCode_ERROR_CODE_UNAVAILABLE, Detail: "store unavailable: " + err.Error()}
}

func invalidCredentials() error {
	return failf(pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS, "", "invalid credentials")
}

// LoginInput is a login request. Password is never logged.
type LoginInput struct {
	AccountName string
	Password    string
	DeviceID    string
	ClientBuild string
	RemoteIP    string
}

// LoginResult is a successful authentication: Session is set when
// Outcome is LoginReady, Takeover when it is LoginTakeoverRequired.
type LoginResult struct {
	AccountID int64
	Outcome   LoginOutcome
	Session   IssuedSession
	Takeover  IssuedTakeover
	RealName  RealNameResult
}

// Login authenticates a user name and password (P1-B03).
func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	ident := strings.ToLower(in.AccountName)
	keys := authKeys(ident, in.DeviceID, in.RemoteIP)
	nowMs := s.d.Clock.Now().UnixMilli()
	v, err := s.d.Limiter.CheckLogin(ctx, keys, nowMs)
	if err != nil {
		return LoginResult{}, unavailable(err)
	}
	if v != VerdictAllowed {
		s.d.Log.Info(ctx, "login rate limited", slog.Int("verdict", int(v)))
		return LoginResult{}, verdictError(v)
	}
	acct, err := s.authenticate(ctx, ident, in.Password)
	if err != nil {
		if CodeOf(err) == pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS {
			if _, ferr := s.d.Limiter.RecordLoginFailure(ctx, keys.LoginHash, s.salt(), nowMs); ferr != nil {
				return LoginResult{}, unavailable(ferr)
			}
		}
		return LoginResult{}, err
	}
	if err := admissible(acct); err != nil {
		return LoginResult{}, err
	}
	rn, err := s.cfg.RealName.Check(ctx, acct.ID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("account: real-name check: %w", err)
	}
	if tk, online, err := s.takeoverIfOnline(ctx, acct, keys.DeviceHash); err != nil || online {
		return LoginResult{AccountID: acct.ID, Outcome: LoginTakeoverRequired, Takeover: tk, RealName: rn}, err
	}
	if acct, err = s.replaceSession(ctx, acct); err != nil {
		return LoginResult{}, err
	}
	sess, err := s.issueSession(ctx, acct, keys.DeviceHash)
	if err != nil {
		return LoginResult{}, err
	}
	s.d.Events.Emit(ctx, Event{Name: EventSessionAuthenticated, DedupKey: sess.TokenHash, TestMarked: s.testMark(ctx, acct.ID), Fields: map[string]any{
		"auth_method": authMethodPwd, "new_account": false, "risk_result": riskAllow,
		"account_id": strconv.FormatInt(acct.ID, 10),
	}})
	return LoginResult{AccountID: acct.ID, Outcome: LoginReady, Session: sess, RealName: rn}, nil
}

// authenticate verifies the password. A missing account still costs one
// Argon2id computation against a dummy hash with the configured parameters,
// so response time does not reveal whether the account exists.
func (s *Service) authenticate(ctx context.Context, ident, password string) (Account, error) {
	cred, err := s.d.Accounts.CredentialByIdentifier(ctx, MethodPwd, ident)
	if errors.Is(err, ErrNotFound) {
		if _, gerr := s.check(ctx, password, s.dummyHash); CodeOf(gerr) == pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
			return Account{}, gerr
		}
		return Account{}, invalidCredentials()
	}
	if err != nil {
		return Account{}, unavailable(err)
	}
	ok, err := s.check(ctx, password, cred.SecretHash)
	if CodeOf(err) == pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		return Account{}, err
	}
	if err != nil {
		return Account{}, fmt.Errorf("account: verify %d: %w", cred.AccountID, err)
	}
	if !ok {
		return Account{}, invalidCredentials()
	}
	s.rehash(ctx, cred, password)
	acct, err := s.d.Accounts.AccountByID(ctx, cred.AccountID)
	if err != nil {
		return Account{}, unavailable(err)
	}
	return acct, nil
}

// admissible applies the business state (persist/README.md §5.2: status
// and deletion_state are both checked). Frozen and banned share the frozen
// code (15§2.1 maps permanent bans to 冻结).
func admissible(a Account) error {
	if a.DeletionState != DeletionNone {
		return invalidCredentials()
	}
	switch a.Status {
	case StatusNormal, StatusRestricted:
		return nil
	case StatusFrozen, StatusBanned:
		return failf(pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_FROZEN, "", "account %s", a.Status)
	}
	return fmt.Errorf("account: unknown status %q of %d", a.Status, a.ID)
}
