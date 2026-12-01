package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// BotNamePrefix is reserved for bot (load test) accounts (P2-B17): player
// registration refuses it, the bot path requires it and sets accounts.is_test.
// The prefix is judged only here and in the 00007 backfill; at run time the
// test mark is read through IsTestAccount, never from the name.
const BotNamePrefix = "bot_"

// reservedForBots reports whether a normalised (lower-case) login identifier
// uses the bot prefix, so the check is case-insensitive.
func reservedForBots(ident string) bool { return strings.HasPrefix(ident, BotNamePrefix) }

// ProvisionBotInput creates one bot account. Password is never logged.
type ProvisionBotInput struct {
	RequestID   string
	AccountName string
	Password    string
}

// ProvisionBot creates a bot account without the per-IP registration rate
// limit (DEC-2026-142①, ISS-166). It refuses formal environments, names
// without BotNamePrefix and passwords that fail the credential policy. A name
// that already exists is not an error: created is false and the existing
// account's ID is returned, so an interrupted batch can be repeated.
func (s *Service) ProvisionBot(ctx context.Context, in ProvisionBotInput) (accountID int64, created bool, err error) {
	if s.cfg.Env.Formal() {
		return 0, false, failf(pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED, "", "bot provisioning is not available in %s", s.cfg.Env)
	}
	ident, err := s.cfg.Policy.NormalizeAccountName(in.AccountName)
	if err != nil {
		return 0, false, err
	}
	if !reservedForBots(ident) {
		return 0, false, failf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "account_name", "bot account names start with %s", BotNamePrefix)
	}
	if err := s.cfg.Policy.CheckPassword(in.Password); err != nil {
		return 0, false, err
	}
	hash, err := s.hash(ctx, in.Password)
	if err != nil {
		if CodeOf(err) == pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
			return 0, false, err
		}
		return 0, false, fmt.Errorf("account: provision bot: %w", err)
	}
	now := s.d.Clock.Now()
	acct := Account{ID: int64(s.d.IDs.Next()), AuthState: AuthAuthenticated, IsTest: true, CreatedAt: now, UpdatedAt: now}
	cred := Credential{ID: int64(s.d.IDs.Next()), AccountID: acct.ID, Method: MethodPwd, Identifier: ident,
		SecretHash: hash, CreatedAt: now, UpdatedAt: now}
	if err := s.d.Accounts.CreateAccount(ctx, acct, cred); err != nil {
		if !errors.Is(err, ErrIdentifierTaken) {
			return 0, false, fmt.Errorf("account: provision bot: %w", err)
		}
		existing, e := s.d.Accounts.CredentialByIdentifier(ctx, MethodPwd, ident)
		if e != nil {
			return 0, false, fmt.Errorf("account: provision bot: existing account: %w", e)
		}
		return existing.AccountID, false, nil
	}
	// Audit: the test mark is set here, at creation (P2-B17).
	s.d.Log.Info(ctx, "bot account provisioned", slog.Int64("account_id", acct.ID), slog.Bool("is_test", acct.IsTest),
		log.RequestID(in.RequestID))
	return acct.ID, true, nil
}
