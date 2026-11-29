package account

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"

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
}

// Events receives telemetry events. Emit must not block.
type Events interface {
	Emit(ctx context.Context, e Event)
}

// NopEvents drops every event.
type NopEvents struct{}

// Emit implements Events.
func (NopEvents) Emit(context.Context, Event) {}

// Event names (06_data/03 §3).
const (
	EventSessionAuthenticated = "account.session.authenticated"
	authMethodPwd             = "PASSWORD"
	riskAllow                 = "ALLOW"
)

// Config is the account service's runtime configuration.
type Config struct {
	Env      Environment
	Argon2   Argon2Params
	Policy   CredentialPolicy
	RealName RealNameChecker
}

// Deps are the service's collaborators.
type Deps struct {
	Accounts Accounts
	IDs      id.Generator
	Clock    clock.Clock
	Log      log.Logger
	Events   Events
	Random   io.Reader // crypto/rand.Reader when nil
}

// Service implements registration (P1-B02) and, in later tasks, login,
// sessions and characters.
type Service struct {
	cfg Config
	d   Deps
}

// NewService validates the configuration and wires the service.
func NewService(cfg Config, d Deps) (*Service, error) {
	if err := cfg.Argon2.Validate(); err != nil {
		return nil, err
	}
	if err := cfg.Policy.Validate(); err != nil {
		return nil, err
	}
	if cfg.RealName == nil {
		return nil, errors.New("account: no real-name checker assembled")
	}
	if d.Accounts == nil || d.IDs == nil || d.Clock == nil || d.Log == nil {
		return nil, errors.New("account: missing dependency")
	}
	if d.Events == nil {
		d.Events = NopEvents{}
	}
	if d.Random == nil {
		d.Random = rand.Reader
	}
	return &Service{cfg: cfg, d: d}, nil
}

// RegisterInput is a registration request. Password is never logged.
type RegisterInput struct {
	RequestID   string
	AccountName string
	Password    string
	DeviceID    string
	ClientBuild string
	RemoteIP    string
}

// Register validates the name and password, stores an Argon2id hash and
// creates the account. It does not log in.
func (s *Service) Register(ctx context.Context, in RegisterInput) (int64, error) {
	ident, err := s.cfg.Policy.NormalizeAccountName(in.AccountName)
	if err != nil {
		return 0, err
	}
	if err := s.cfg.Policy.CheckPassword(in.Password); err != nil {
		return 0, err
	}
	hash, err := HashPassword(in.Password, s.cfg.Argon2, s.d.Random)
	if err != nil {
		return 0, fmt.Errorf("account: register: %w", err)
	}
	now := s.d.Clock.Now()
	acct := Account{ID: int64(s.d.IDs.Next()), AuthState: AuthAuthenticated, CreatedAt: now, UpdatedAt: now}
	cred := Credential{ID: int64(s.d.IDs.Next()), AccountID: acct.ID, Method: MethodPwd, Identifier: ident,
		SecretHash: hash, CreatedAt: now, UpdatedAt: now}
	if err := s.d.Accounts.CreateAccount(ctx, acct, cred); err != nil {
		if errors.Is(err, ErrIdentifierTaken) {
			return 0, failf(pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_TAKEN, "account_name", "already registered")
		}
		return 0, fmt.Errorf("account: register: %w", err)
	}
	s.d.Log.Info(ctx, "account registered", slog.Int64("account_id", acct.ID), log.RequestID(in.RequestID))
	s.d.Events.Emit(ctx, Event{Name: EventSessionAuthenticated, DedupKey: in.RequestID, Fields: map[string]any{
		"auth_method": authMethodPwd, "new_account": true, "risk_result": riskAllow, "account_id": strconv.FormatInt(acct.ID, 10),
	}})
	return acct.ID, nil
}
