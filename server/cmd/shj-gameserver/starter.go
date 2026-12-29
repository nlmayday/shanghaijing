package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/starter"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// registerStarter adds the starter weapon command (ISS-305①) in every
// environment and returns the bound kits; none when no class names a
// starting bundle.
func registerStarter(reg *tx.Registry, p *prepared, stash starter.Overflow) (bind.StarterKits, error) {
	b := bind.Bind(p.snap)
	if !b.Item.OK() {
		return nil, fmt.Errorf("starter: item package: %w", b.Item.Err)
	}
	kits, err := bind.BindStarter(p.snap, b.Item.Params)
	if err != nil || len(kits) == 0 {
		return nil, err
	}
	return kits, starter.Register(reg, starter.Deps{Kits: kits, Item: b.Item.Params, Stash: stash})
}

// newStarterEnsurer wraps the initial-asset back-fill with the starter
// grant; without kits it is the back-fill alone.
func newStarterEnsurer(base commitpool.Ensurer, kits bind.StarterKits, exec starter.Executor, pool *pgxpool.Pool,
	clk clock.Clock, logger log.Logger) (commitpool.Ensurer, error) {
	if len(kits) == 0 {
		return base, nil
	}
	g, err := starter.NewGranter(exec, characterClasses{db: accountdb.New(pool)}, kits, clk)
	if err != nil {
		return nil, err
	}
	return starterEnsurer{base: base, grant: g.Grant, log: logger}, nil
}

// starterEnsurer runs on a character's first view or command in this
// process: the back-fill first (its failure fails the request), then the
// starter grant, whose failure is logged and never blocks entry; the grant
// is retried on the character's first request after the next start.
type starterEnsurer struct {
	base  commitpool.Ensurer
	grant func(ctx context.Context, character, account int64) error
	log   log.Logger
}

// EnsureAssets implements commitpool.Ensurer.
func (s starterEnsurer) EnsureAssets(ctx context.Context, character, account int64) error {
	if err := s.base.EnsureAssets(ctx, character, account); err != nil {
		return err
	}
	if err := s.grant(ctx, character, account); err != nil {
		s.log.Warn(ctx, "starter weapon not granted", log.RoleID(character), log.RequestID(starter.RequestID(character)),
			slog.String("err", err.Error()))
	}
	return nil
}

// characterClasses reads a character's class from the account store.
type characterClasses struct{ db *accountdb.Store }

func (c characterClasses) ClassOf(ctx context.Context, character int64) (string, error) {
	ch, err := c.db.CharacterByID(ctx, character)
	if err != nil {
		return "", err
	}
	return ch.ClassID, nil
}
