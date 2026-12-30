package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/gmgrant"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// registerGrant adds the GM test grant's asset command (P2-S06) in dev and
// test environments; formal environments have no handler, so the operation
// answers NOT_IMPLEMENTED there. Equipment grants need the item package; when
// it did not bind, stacks still work and equipment answers UNAVAILABLE.
func registerGrant(reg *tx.Registry, p *prepared, pool *pgxpool.Pool, k grantKernel, logger log.Logger) error {
	if p.s.env.Formal() {
		return nil
	}
	ledger, _, err := newLedger(p, pool, k.clk, k.ids, k.events)
	if err != nil {
		return err
	}
	d := gmgrant.Deps{Templates: gmgrant.BindTemplates(p.snap), Tests: accountdb.New(pool), Ledger: ledger,
		Cultivator: k.growth}
	if b := bind.Bind(p.snap); b.Item.OK() {
		params := b.Item.Params
		d.Item = &params
	} else {
		logger.Warn(context.Background(), "gm grant: item package did not bind; equipment grants unavailable",
			slog.String("err", b.Item.Err.Error()))
	}
	return gmgrant.Register(reg, d)
}

// grantKernel is what the grant's currency and cultivation lines need
// from the asset kernel (P2-D09): the wallet ledger's clock, IDs and events
// and the realm rules of this environment.
type grantKernel struct {
	clk    clock.Clock
	ids    id.Generator
	events telemetry.Emitter
	growth realm.Rules
}

// grantRefresher is the world side of the grant's view refresh, and of the
// progress reread after a grant with cultivation (P2-D09).
type grantRefresher interface {
	RefreshAssets(c port.CharacterID, kinds []pb.AssetViewKind) error
	progressRefresher
}

// grantsFor returns the GM grant hook for dev and test environments and nil
// for staging and production (like bot provisioning, DEC-2026-142①), and
// when GM debug is disabled.
func (a *app) grantsFor(pool *pgxpool.Pool, w grantRefresher) (gmapi.ItemGranter, error) {
	if a.p.s.env.Formal() || a.p.gmDisabled {
		return nil, nil
	}
	svc, err := gmgrant.NewService(gmgrant.ServiceDeps{Exec: a.assets.exec, Accounts: itemdb.New(pool), Clock: a.clk,
		Ensure: a.assets.backfill.EnsureAssets, Refresh: refreshWith(w), RefreshProgress: progressRefreshWith(w),
		Decorate: a.assets.decorate,
		Log:      slog.New(bridgeHandler{log: a.log})})
	if err != nil {
		return nil, err
	}
	return grantAdapter{svc: svc}, nil
}

// refreshWith pushes the bag and wallet views to a character in a map; a
// character in no map is not an error (it reads the view on entry).
func refreshWith(w grantRefresher) func(int64) (bool, error) {
	return func(c int64) (bool, error) {
		err := w.RefreshAssets(port.CharacterID(c), []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS})
		if port.CodeOf(err) == pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
			return false, nil
		}
		return err == nil, err
	}
}

// grantAdapter lets the GM service call the grant service; grant errors are
// re-expressed as port errors with the same code.
type grantAdapter struct{ svc *gmgrant.Service }

func (g grantAdapter) GrantTestItems(ctx context.Context, _ port.GMCaller, req *pb.GrantTestItemsRequest) (*pb.GrantTestItemsResponse, error) {
	resp, err := g.svc.Grant(ctx, req)
	var ge *gmgrant.Error
	if errors.As(err, &ge) {
		return nil, port.Errorf(ge.Code, "%s", ge.Detail)
	}
	return resp, err
}
