package gmgrant

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Executor runs asset commands (asset/tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
}

// Accounts maps a character to its account; 0 when the character does not
// exist.
type Accounts interface {
	AccountOf(ctx context.Context, character int64) (int64, error)
}

// ServiceDeps are the service's collaborators. Ensure, Refresh and
// Decorate are optional.
type ServiceDeps struct {
	Exec     Executor
	Accounts Accounts
	Clock    clock.Clock
	// Ensure creates the character's missing initial containers (P2-B05
	// back-fill) before the grant.
	Ensure func(ctx context.Context, character, account int64) error
	// Refresh pushes a fresh asset view to the character when it is in a
	// map (B04 passive credit, world.Service.RefreshAssets); false when it
	// is not in one.
	Refresh func(character int64) (bool, error)
	// RefreshProgress asks the world to reread the progress of a character
	// in a map after a grant with cultivation (world.Service.RefreshProgress,
	// P2-D09); false when it is in none.
	RefreshProgress func(character int64) (bool, error)
	// Decorate fills the configuration-derived view fields of the result.
	Decorate func(*pb.AssetViewSync)
	// Log records a failed refresh push (the grant itself is committed).
	Log *slog.Logger
}

// Service grants test items through the asset executor.
type Service struct{ d ServiceDeps }

// NewService checks the dependencies.
func NewService(d ServiceDeps) (*Service, error) {
	if d.Exec == nil || d.Accounts == nil || d.Clock == nil {
		return nil, errors.New("gmgrant: NewService needs Exec, Accounts and Clock")
	}
	return &Service{d: d}, nil
}

// Error is a grant that did not succeed: the asset result's code (or the
// service's own refusal) and a developer detail.
type Error struct {
	Code   pb.ErrorCode
	Detail string
}

func (e *Error) Error() string { return fmt.Sprintf("gmgrant: %s: %s", e.Code, e.Detail) }

// Grant runs one grant request to its result: the character's account, the
// container back-fill, one server-built GM_GRANT command, then the view
// decoration and the refresh of an online character. A result other than
// SUCCESS is an *Error with the result's code.
func (s *Service) Grant(ctx context.Context, req *pb.GrantTestItemsRequest) (*pb.GrantTestItemsResponse, error) {
	char, err := strconv.ParseInt(req.GetCharacterId(), 10, 64)
	if err != nil || char <= 0 {
		return nil, &Error{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Detail: "character_id is not a character ID"}
	}
	acct, err := s.d.Accounts.AccountOf(ctx, char)
	if err != nil {
		return nil, fmt.Errorf("gmgrant: account of %d: %w", char, err)
	}
	if acct == 0 {
		return nil, &Error{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, Detail: "no character " + req.GetCharacterId()}
	}
	if s.d.Ensure != nil {
		if err := s.d.Ensure(ctx, char, acct); err != nil {
			return nil, fmt.Errorf("gmgrant: containers of %d: %w", char, err)
		}
	}
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_GM_GRANT,
		req.GetRequestId(), req, s.d.Clock.Now())
	if err != nil {
		return nil, &Error{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Detail: err.Error()}
	}
	res := s.d.Exec.Execute(ctx, cmd).Result
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		return nil, &Error{Code: res.GetErrorCode(), Detail: res.GetResult().String()}
	}
	if s.d.Decorate != nil && res.GetViews() != nil {
		s.d.Decorate(res.GetViews())
	}
	resp := &pb.GrantTestItemsResponse{Result: res, ViewRefreshed: s.refresh(s.d.Refresh, char)}
	if req.GetCultivation() > 0 {
		resp.ProgressRefreshed = s.refresh(s.d.RefreshProgress, char)
	}
	return resp, nil
}

// refresh pushes the new view or progress to an online character; a failed
// push is not a failed grant (it is committed), the next read shows it.
func (s *Service) refresh(push func(int64) (bool, error), char int64) bool {
	if push == nil {
		return false
	}
	ok, err := push(char)
	if err != nil && s.d.Log != nil {
		s.d.Log.Warn("gm grant view refresh failed", "character_id", char, "err", err)
	}
	return ok && err == nil
}
