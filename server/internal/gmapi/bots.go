package gmapi

import (
	"context"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// maxBotBatch bounds one ProvisionBotAccounts call (engineering bound: each
// account costs one Argon2id hash).
const maxBotBatch = 200

// BotProvisioner creates bot (load test) accounts without the registration
// rate limit (DEC-2026-142①, ISS-166). It is declared here, at the user, and
// implemented over the account service by the game server assembly, which
// passes it only in dev and test environments: DebugConfig refuses a
// provisioner together with Disabled. Errors must carry a port error code
// (port.CodeOf); created is false when the name already existed.
type BotProvisioner interface {
	ProvisionBot(ctx context.Context, by port.GMCaller, accountName, password string) (created bool, err error)
}

func checkProvisionBots(r *pb.ProvisionBotAccountsRequest) (string, error) {
	n := len(r.GetAccounts())
	target := "bots:" + strconv.Itoa(n)
	if n < 1 || n > maxBotBatch {
		return target, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "accounts must be 1..%d", maxBotBatch)
	}
	return target, nil
}

// provisionBots creates the accounts in order and stops at the first failure.
func (s *DebugServer) provisionBots(ctx context.Context, by port.GMCaller, r *pb.ProvisionBotAccountsRequest) (*pb.ProvisionBotAccountsResponse, error) {
	out := make([]*pb.BotAccountResult, 0, len(r.GetAccounts()))
	for _, a := range r.GetAccounts() {
		created, err := s.cfg.Bots.ProvisionBot(ctx, by, a.GetAccountName(), a.GetPassword())
		if err != nil {
			return nil, err
		}
		out = append(out, &pb.BotAccountResult{AccountName: a.GetAccountName(), Created: created})
	}
	return &pb.ProvisionBotAccountsResponse{Results: out}, nil
}
