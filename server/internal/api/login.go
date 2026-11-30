package api

import (
	"net/http"
	"strconv"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func realNameCheck(r account.RealNameResult) pb.RealNameCheck {
	switch r {
	case account.RealNameVerified:
		return pb.RealNameCheck_REAL_NAME_CHECK_VERIFIED
	case account.RealNameSkippedDev:
		return pb.RealNameCheck_REAL_NAME_CHECK_SKIPPED_DEV
	}
	return pb.RealNameCheck_REAL_NAME_CHECK_UNSPECIFIED
}

func (s *AccountServer) login(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.LoginRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	res, err := s.backend.Login(r.Context(), account.LoginInput{
		AccountName: req.GetAccountName(), Password: req.GetPassword(), DeviceID: req.GetDeviceId(),
		ClientBuild: req.GetClientBuild(), RemoteIP: s.ip(r),
	})
	if err != nil {
		return nil, err
	}
	out := &pb.LoginResponse{
		Outcome:                pb.LoginOutcome_LOGIN_OUTCOME_READY,
		AccountId:              strconv.FormatInt(res.AccountID, 10),
		SessionToken:           res.Session.Token,
		SessionExpiresAtUnixMs: res.Session.ExpiresAtMs,
		RealNameCheck:          realNameCheck(res.RealName),
	}
	if res.Outcome == account.LoginTakeoverRequired {
		// The old device is still online (P1-B10): no session yet.
		out.Outcome = pb.LoginOutcome_LOGIN_OUTCOME_TAKEOVER_REQUIRED
		out.SessionToken, out.SessionExpiresAtUnixMs = "", 0
		out.TakeoverToken, out.TakeoverExpiresAtUnixMs = res.Takeover.Token, res.Takeover.ExpiresAtMs
	}
	return out, nil
}

// confirmTakeover reads the takeover token from the body only; the
// Authorization header is ignored (DEC-2026-115).
func (s *AccountServer) confirmTakeover(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.ConfirmTakeoverRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	sess, err := s.backend.ConfirmTakeover(r.Context(), req.GetTakeoverToken(), req.GetConfirm())
	if err != nil {
		return nil, err
	}
	return &pb.ConfirmTakeoverResponse{SessionToken: sess.Token, SessionExpiresAtUnixMs: sess.ExpiresAtMs}, nil
}
