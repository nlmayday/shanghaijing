package realm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Executor runs asset commands (asset/tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
}

// CharacterAccounts maps a character to its account; 0 when the character
// does not exist (persist/itemdb.Store.AccountOf).
type CharacterAccounts interface {
	AccountOf(ctx context.Context, character int64) (int64, error)
}

// GMNodeServiceDeps are the GM node service's collaborators. Refresh and
// Log are optional.
type GMNodeServiceDeps struct {
	Exec     Executor
	Accounts CharacterAccounts
	// Audit reads gm_realm_node_sets (a pool).
	Audit progressdb.Querier
	Clock clock.Clock
	// Refresh asks the world to reread the character's progress, skill
	// loadout and capacities when it is in a map, applied on its map loop
	// (world.Service.ReloadRealm, ISS-408); false when it is not.
	Refresh func(ctx context.Context, character int64) (bool, error)
	// Log records a failed refresh (the set itself is committed).
	Log *slog.Logger
}

// GMNodeService runs GM realm node sets through the asset executor.
type GMNodeService struct{ d GMNodeServiceDeps }

// NewGMNodeService checks the dependencies.
func NewGMNodeService(d GMNodeServiceDeps) (*GMNodeService, error) {
	if d.Exec == nil || d.Accounts == nil || d.Audit == nil || d.Clock == nil {
		return nil, errors.New("realm: NewGMNodeService needs Exec, Accounts, Audit and Clock")
	}
	return &GMNodeService{d: d}, nil
}

// GMError is a GM node set that did not succeed: the asset result's code
// (or the service's own refusal) and a developer detail.
type GMError struct {
	Code   pb.ErrorCode
	Detail string
}

func (e *GMError) Error() string { return fmt.Sprintf("realm: gm node set: %s: %s", e.Code, e.Detail) }

// Set runs one request: the character's account, one server-built
// GM_SET_REALM_NODE command by operator, then the audit row of the
// request (the original from and to, on a replay too) and the world
// refresh. A result other than SUCCESS is a *GMError with its code.
func (s *GMNodeService) Set(ctx context.Context, operator string, req *pb.SetTestRealmNodeRequest) (*pb.SetTestRealmNodeResponse, error) {
	char, err := strconv.ParseInt(req.GetCharacterId(), 10, 64)
	if err != nil || char <= 0 {
		return nil, &GMError{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Detail: "character_id is not a character ID"}
	}
	acct, err := s.d.Accounts.AccountOf(ctx, char)
	if err != nil {
		return nil, fmt.Errorf("realm: account of %d: %w", char, err)
	}
	if acct == 0 {
		return nil, &GMError{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, Detail: "no character " + req.GetCharacterId()}
	}
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_GM_SET_REALM_NODE,
		req.GetRequestId(), &pb.GmRealmNodeSet{Node: req.GetNode(), Operator: operator}, s.d.Clock.Now())
	if err != nil {
		return nil, &GMError{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Detail: err.Error()}
	}
	reply := s.d.Exec.Execute(ctx, cmd)
	res := reply.Result
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		return nil, &GMError{Code: res.GetErrorCode(), Detail: res.GetResult().String()}
	}
	set, found, err := progressdb.GMNodeSetOf(ctx, s.d.Audit, char, req.GetRequestId())
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("realm: committed gm node set %d/%s has no audit row", char, req.GetRequestId())
	}
	resp := &pb.SetTestRealmNodeResponse{Result: res, FromNode: uint32(set.From), ToNode: uint32(set.To)}
	if !reply.Replayed {
		resp.ProgressRefreshed = s.refresh(ctx, char)
	}
	return resp, nil
}

// refresh tells the world to reread what the set changed; a failed reload
// is not a failed set (it is committed), the next join reads it all.
func (s *GMNodeService) refresh(ctx context.Context, char int64) bool {
	if s.d.Refresh == nil {
		return false
	}
	ok, err := s.d.Refresh(ctx, char)
	if err != nil && s.d.Log != nil {
		s.d.Log.Warn("gm realm node refresh failed", "character_id", char, "err", err)
	}
	return ok && err == nil
}
