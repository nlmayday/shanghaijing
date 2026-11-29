package account

import (
	"context"
	"log/slog"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// hashGate bounds concurrent Argon2id computations (ISS-150 ruling). Each
// computation holds m KiB of memory, so the gate caps the hashing memory at
// m × slots however many logins arrive. A request that cannot get a slot
// within the wait fails with UNAVAILABLE ("service busy").
type hashGate struct {
	slots chan struct{}
	wait  time.Duration
}

func newHashGate(n int, wait time.Duration) *hashGate {
	return &hashGate{slots: make(chan struct{}, n), wait: wait}
}

func busy(detail string) error {
	return &Error{Code: pb.ErrorCode_ERROR_CODE_UNAVAILABLE, Detail: "password hashing busy: " + detail}
}

// do runs fn holding one slot.
func (g *hashGate) do(ctx context.Context, fn func()) error {
	select {
	case g.slots <- struct{}{}:
	default:
		t := time.NewTimer(g.wait)
		defer t.Stop()
		select {
		case g.slots <- struct{}{}:
		case <-t.C:
			return busy("queue wait exceeded")
		case <-ctx.Done():
			return busy(ctx.Err().Error())
		}
	}
	defer func() { <-g.slots }()
	fn()
	return nil
}

// hash computes a new hash with the configured parameters inside the gate.
func (s *Service) hash(ctx context.Context, password string) (string, error) {
	var phc string
	var herr error
	if err := s.gate.do(ctx, func() { phc, herr = HashPassword(password, s.cfg.Argon2, s.d.Random) }); err != nil {
		return "", err
	}
	return phc, herr
}

// check verifies a password against a stored hash inside the gate.
func (s *Service) check(ctx context.Context, password, phc string) (bool, error) {
	var ok bool
	var verr error
	if err := s.gate.do(ctx, func() { ok, verr = s.verify(password, phc) }); err != nil {
		return false, err
	}
	return ok, verr
}

// rehash replaces a hash made with older parameters after a successful
// login. Failure only logs: the old hash still verifies, and the next login
// tries again. The compare-and-set keeps a concurrent password change.
func (s *Service) rehash(ctx context.Context, cred Credential, password string) {
	if !NeedsRehash(cred.SecretHash, s.cfg.Argon2) {
		return
	}
	phc, err := s.hash(ctx, password)
	if err == nil {
		_, err = s.d.Accounts.UpdateSecretHash(ctx, cred.ID, cred.SecretHash, phc, s.d.Clock.Now())
	}
	if err != nil {
		s.d.Log.Warn(ctx, "password rehash skipped", slog.Int64("account_id", cred.AccountID), slog.String("error", err.Error()))
		return
	}
	s.d.Log.Info(ctx, "password rehashed with current parameters", slog.Int64("account_id", cred.AccountID))
}
