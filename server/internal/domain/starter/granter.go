package starter

import (
	"context"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Executor runs asset commands (asset/tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
}

// Classes reads a character's class (characters.class_id).
type Classes interface {
	ClassOf(ctx context.Context, character int64) (string, error)
}

// Granter submits the starter grant of a character; the game server runs
// it once per character per process before the character's first view or
// command (commit pool Ensurer), so new and existing characters alike get
// the weapon on their next entry.
type Granter struct {
	exec    Executor
	classes Classes
	kits    bind.StarterKits
	clock   clock.Clock
}

// NewGranter checks the dependencies.
func NewGranter(exec Executor, classes Classes, kits bind.StarterKits, clk clock.Clock) (*Granter, error) {
	if exec == nil || classes == nil || clk == nil {
		return nil, errors.New("starter: NewGranter needs Exec, Classes and Clock")
	}
	return &Granter{exec: exec, classes: classes, kits: kits, clock: clk}, nil
}

// ResultError is a grant whose result was not SUCCESS.
type ResultError struct {
	Result pb.AssetResult
	Code   pb.ErrorCode
}

func (e *ResultError) Error() string { return fmt.Sprintf("starter: %s %s", e.Result, e.Code) }

// Grant submits the character's STARTER_GRANT under its fixed request ID.
// A class without a starter kit gets nothing; a result other than SUCCESS
// is a *ResultError.
func (g *Granter) Grant(ctx context.Context, character, account int64) error {
	class, err := g.classes.ClassOf(ctx, character)
	if err != nil {
		return fmt.Errorf("starter: class of %d: %w", character, err)
	}
	kit, ok := g.kits[build.ClassID(class)]
	if !ok {
		return nil
	}
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, character, account, pb.AssetOperation_ASSET_OPERATION_STARTER_GRANT,
		RequestID(character), &pb.StarterGrant{ClassId: class, BundleId: kit.Bundle}, g.clock.Now())
	if err != nil {
		return err
	}
	rep := g.exec.Execute(ctx, cmd)
	if r := rep.Result.GetResult(); r != pb.AssetResult_ASSET_RESULT_SUCCESS {
		return &ResultError{Result: r, Code: rep.Result.GetErrorCode()}
	}
	return nil
}
