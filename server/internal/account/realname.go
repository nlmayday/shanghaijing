package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// Environment is the deployment environment of the process; the same values
// as the configuration's environment_scope (persist/README.md §6.1).
type Environment string

// Deployment environments.
const (
	EnvDev        Environment = "dev"
	EnvTest       Environment = "test"
	EnvStaging    Environment = "staging"
	EnvProduction Environment = "production"
)

// ParseEnvironment accepts exactly one of the four environment names.
func ParseEnvironment(s string) (Environment, error) {
	switch e := Environment(s); e {
	case EnvDev, EnvTest, EnvStaging, EnvProduction:
		return e, nil
	}
	return "", fmt.Errorf("account: unknown environment %q (want dev, test, staging or production)", s)
}

// Formal reports whether e is a formal (non-development) environment, in
// which development shortcuts must not be assembled.
func (e Environment) Formal() bool { return e != EnvDev && e != EnvTest }

// RealNameResult is the answer of a real-name check (DEC-2026-106⑤).
type RealNameResult int

// Real-name check results.
const (
	RealNameUnknown RealNameResult = iota
	// RealNameVerified: the account passed a real verification.
	RealNameVerified
	// RealNameSkippedDev: development pass-through; character creation is
	// allowed, the account's realname_state stays UNVERIFIED.
	RealNameSkippedDev
)

// RealNameChecker answers whether an account may create characters. It
// never writes the account's realname fields; the real implementation
// arrives with P8.
type RealNameChecker interface {
	Check(ctx context.Context, accountID int64) (RealNameResult, error)
}

// ErrPassthroughInFormalEnv is returned when the development pass-through
// is assembled with a formal environment configuration.
var ErrPassthroughInFormalEnv = errors.New("account: real-name pass-through may only be assembled in dev or test")

type devPassthrough struct{}

func (devPassthrough) Check(context.Context, int64) (RealNameResult, error) {
	return RealNameSkippedDev, nil
}

// NewDevPassthrough assembles the development real-name pass-through. It
// refuses any environment other than dev and test, so a production
// configuration cannot enable it by flipping a switch (DEC-2026-106⑤), and
// logs a prominent warning when it is assembled.
func NewDevPassthrough(ctx context.Context, env Environment, logger log.Logger) (RealNameChecker, error) {
	if env.Formal() {
		return nil, fmt.Errorf("%w: environment %q", ErrPassthroughInFormalEnv, env)
	}
	logger.Warn(ctx, "!!! REAL-NAME CHECK BYPASSED: development pass-through assembled; accounts stay UNVERIFIED !!!",
		slog.String("environment", string(env)))
	return devPassthrough{}, nil
}
