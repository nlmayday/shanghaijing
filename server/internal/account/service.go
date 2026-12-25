package account

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// Event is one telemetry event (06_data/03). The sink is defined here, at
// the user; the telemetry line adapts it when its interface lands.
type Event struct {
	Name     string
	DedupKey string
	Fields   map[string]any
	// TestMarked is the account's test mark (accounts.is_test read through
	// Accounts.IsTestAccount; ISS-285, DEC-2026-151①).
	TestMarked bool
}

// Events receives telemetry events. Emit must not block.
type Events interface {
	Emit(ctx context.Context, e Event)
}

// testMark is the account's test mark for its events (ISS-285). The event
// follows a committed fact, so an unreadable mark is logged and the event
// goes out unmarked.
func (s *Service) testMark(ctx context.Context, accountID int64) bool {
	test, err := s.d.Accounts.IsTestAccount(ctx, accountID)
	if err != nil {
		s.d.Log.Error(ctx, "account: test mark not read; event emitted unmarked", slog.Int64("account_id", accountID),
			slog.String("error", err.Error()))
		return false
	}
	return test
}

// NopEvents drops every event.
type NopEvents struct{}

// Emit implements Events.
func (NopEvents) Emit(context.Context, Event) {}

// Event names (06_data/03 §3).
const (
	EventSessionAuthenticated = "account.session.authenticated"
	authMethodPwd             = "PASSWORD"
	// riskAllow: the request passed the three rate dimensions (ISS-150④).
	riskAllow = "ALLOW"
)

// Config is the account service's runtime configuration.
type Config struct {
	Env        Environment
	Argon2     Argon2Params
	Policy     CredentialPolicy
	RealName   RealNameChecker
	Session    SessionParams
	Characters CharacterRules
	// HashConcurrency caps simultaneous Argon2id computations (runtime
	// configuration, suggested: the number of CPU cores), so a login surge
	// cannot exhaust memory (m × concurrency).
	HashConcurrency int
	// HashWait is how long a request queues for a hashing slot before it
	// fails with UNAVAILABLE.
	HashWait time.Duration
	// InitialAssets are the containers and wallets every new character gets
	// in its creation transaction (P2-B05, CORE-001); empty creates none.
	InitialAssets InitialAssets
	// Deletion are the character deletion rules (P2-B16); checked only
	// when Deps.Lifecycles is assembled.
	Deletion DeletionRules
	// Agreement is the current registration agreement (P2-B18).
	Agreement AgreementRules
}

// Deps are the service's collaborators.
type Deps struct {
	Accounts   Accounts
	Characters Characters
	Limiter    AuthLimiter
	Sessions   SessionStore
	Leases     LeaseReader
	// Connections ends the world connections of superseded sessions
	// (gateway.Gateway, wired through ConnectionEnderFunc; P1-B10).
	Connections ConnectionEnder
	IDs         id.Generator
	Clock       clock.Clock
	Log         log.Logger
	Events      Events
	Random      io.Reader // crypto/rand.Reader when nil
	// Lifecycles and Reverify serve character deletion and restore
	// (P2-B16); assembled together, or neither (the deletion paths then
	// answer UNAVAILABLE).
	Lifecycles Lifecycles
	Reverify   ReverifyStore
}

// Service implements registration, login, sessions and characters.
type Service struct {
	cfg       Config
	d         Deps
	dummyHash string
	verify    func(password, phc string) (bool, error)
	gate      *hashGate
}

func (c Config) validate() error {
	if err := c.Argon2.Validate(); err != nil {
		return err
	}
	if err := c.Policy.Validate(); err != nil {
		return err
	}
	if c.RealName == nil {
		return errors.New("account: no real-name checker assembled")
	}
	if c.HashConcurrency < 1 || c.HashWait <= 0 {
		return fmt.Errorf("account: bad hash gate (concurrency %d, wait %s)", c.HashConcurrency, c.HashWait)
	}
	if err := c.Session.Validate(); err != nil {
		return err
	}
	if err := c.Agreement.Validate(); err != nil {
		return err
	}
	return c.Characters.Validate()
}

// NewService validates the configuration and wires the service.
func NewService(cfg Config, d Deps) (*Service, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if d.Accounts == nil || d.Characters == nil || d.Limiter == nil || d.Sessions == nil || d.Leases == nil ||
		d.Connections == nil || d.IDs == nil || d.Clock == nil || d.Log == nil {
		return nil, errors.New("account: missing dependency")
	}
	if (d.Lifecycles == nil) != (d.Reverify == nil) {
		return nil, errors.New("account: Lifecycles and Reverify are assembled together")
	}
	if d.Lifecycles != nil {
		if err := cfg.Deletion.Validate(); err != nil {
			return nil, err
		}
		if cfg.Session.ReverifyTTLMs <= 0 {
			return nil, errors.New("account: no re-verification token lifetime")
		}
	}
	if d.Events == nil {
		d.Events = NopEvents{}
	}
	if d.Random == nil {
		d.Random = rand.Reader
	}
	// The dummy hash makes a login for a missing account cost the same
	// Argon2id work as a real one (P1-B03).
	dummy, err := HashPassword("", cfg.Argon2, d.Random)
	if err != nil {
		return nil, err
	}
	return &Service{cfg: cfg, d: d, dummyHash: dummy, verify: VerifyPassword,
		gate: newHashGate(cfg.HashConcurrency, cfg.HashWait)}, nil
}

// salt is a random member suffix for sliding-window entries.
func (s *Service) salt() string {
	b := make([]byte, 8)
	_, _ = io.ReadFull(s.d.Random, b)
	return hex.EncodeToString(b)
}

// RegisterInput is a registration request. Password is never logged.
type RegisterInput struct {
	RequestID   string
	AccountName string
	Password    string
	DeviceID    string
	ClientBuild string
	RemoteIP    string
	// AgreementVersion is the registration agreement version the player
	// accepted (P2-B18); it must be the current one.
	AgreementVersion uint32
}

// Register checks the rate limits, validates the name, the password and
// the accepted agreement version, stores an Argon2id hash and creates the
// account with the accepted version and time. It does not log in.
func (s *Service) Register(ctx context.Context, in RegisterInput) (int64, error) {
	keys := authKeys("", in.DeviceID, in.RemoteIP)
	v, err := s.d.Limiter.CheckRegister(ctx, keys, s.salt(), s.d.Clock.Now().UnixMilli())
	if err != nil {
		return 0, unavailable(err)
	}
	if v != VerdictAllowed {
		s.d.Log.Info(ctx, "register rate limited", slog.Int("verdict", int(v)), log.RequestID(in.RequestID))
		return 0, verdictError(v)
	}
	ident, err := s.cfg.Policy.NormalizeAccountName(in.AccountName)
	if err != nil {
		return 0, err
	}
	if reservedForBots(ident) {
		return 0, failf(pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_RESERVED, "account_name", "prefix %s is reserved", BotNamePrefix)
	}
	if err := s.cfg.Policy.CheckPassword(in.Password); err != nil {
		return 0, err
	}
	if int64(in.AgreementVersion) != int64(s.cfg.Agreement.Version) {
		return 0, failf(pb.ErrorCode_ERROR_CODE_ACCOUNT_AGREEMENT_REQUIRED, "agreement_version",
			"agreement version %d is not the current %d", in.AgreementVersion, s.cfg.Agreement.Version)
	}
	hash, err := s.hash(ctx, in.Password)
	if CodeOf(err) == pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		return 0, err
	}
	if err != nil {
		return 0, fmt.Errorf("account: register: %w", err)
	}
	now := s.d.Clock.Now()
	acct := Account{ID: int64(s.d.IDs.Next()), AuthState: AuthAuthenticated, CreatedAt: now, UpdatedAt: now,
		AgreementVersion: s.cfg.Agreement.Version, AgreementAcceptedAt: now}
	cred := Credential{ID: int64(s.d.IDs.Next()), AccountID: acct.ID, Method: MethodPwd, Identifier: ident,
		SecretHash: hash, CreatedAt: now, UpdatedAt: now}
	if err := s.d.Accounts.CreateAccount(ctx, acct, cred); err != nil {
		if errors.Is(err, ErrIdentifierTaken) {
			return 0, failf(pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_TAKEN, "account_name", "already registered")
		}
		return 0, fmt.Errorf("account: register: %w", err)
	}
	s.d.Log.Info(ctx, "account registered", slog.Int64("account_id", acct.ID), log.RequestID(in.RequestID))
	// A player registration is never a test account (only ProvisionBot is).
	s.d.Events.Emit(ctx, Event{Name: EventSessionAuthenticated, DedupKey: in.RequestID, TestMarked: acct.IsTest, Fields: map[string]any{
		"auth_method": authMethodPwd, "new_account": true, "risk_result": riskAllow, "account_id": strconv.FormatInt(acct.ID, 10),
	}})
	return acct.ID, nil
}
