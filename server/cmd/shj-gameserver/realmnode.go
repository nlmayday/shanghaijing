package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// GM realm node set on test characters (P2-S06b, 总指挥 2026-12-25): the
// asset command in dev and test only (formal environments have no handler,
// so the operation answers NOT_IMPLEMENTED there), and the GM debug hook.

// registerGMNode adds GM_SET_REALM_NODE outside formal environments, with
// the capacities and the loadout rules its resets read (ISS-408).
func registerGMNode(reg *tx.Registry, rules realm.Rules, p *prepared, tests realm.TestAccounts) error {
	if p.s.env.Formal() {
		return nil
	}
	lr, err := bindLoadout(p)
	if err != nil {
		return err
	}
	return realm.RegisterGMNode(reg, realm.GMNodeDeps{Rules: rules, Tests: tests, Capacities: p.inventory,
		Skill: lr.Skill, Manuals: lr})
}

// progressRefresher rereads the progress of a character in a map (the GM
// grant with cultivation, the range's node set).
type progressRefresher interface {
	RefreshProgress(c port.CharacterID) error
}

// realmReloader is the world side of the set: reread the progress, the
// skill loadout and the capacities of a character in a map and apply them
// on its map loop (world.Service.ReloadRealm, ISS-408 后续).
type realmReloader interface {
	ReloadRealm(ctx context.Context, c port.CharacterID) (bool, error)
}

// realmNodesFor returns the GM realm node hook for dev and test
// environments and nil for staging and production and when GM debug is
// disabled (like the test grant).
func (a *app) realmNodesFor(pool *pgxpool.Pool, w realmReloader) (gmapi.RealmNodeSetter, error) {
	if a.p.s.env.Formal() || a.p.gmDisabled {
		return nil, nil
	}
	return realmNodesWith(a.assets, pool, a.clk, w, a.log)
}

// realmNodesWith builds the hook over the asset kernel's executor.
func realmNodesWith(k *assetKernel, pool *pgxpool.Pool, clk clock.Clock, w realmReloader, logger log.Logger) (gmapi.RealmNodeSetter, error) {
	svc, err := realm.NewGMNodeService(realm.GMNodeServiceDeps{Exec: k.exec, Accounts: itemdb.New(pool), Audit: pool,
		Clock: clk, Refresh: realmReloadWith(w), Log: slog.New(bridgeHandler{log: logger})})
	if err != nil {
		return nil, err
	}
	return realmNodeAdapter{svc: svc}, nil
}

// progressRefreshWith asks the world to reread the progress; a character
// in no map is not an error (it joins at the new node).
func progressRefreshWith(w progressRefresher) func(int64) (bool, error) {
	return func(c int64) (bool, error) {
		err := w.RefreshProgress(port.CharacterID(c))
		if port.CodeOf(err) == pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
			return false, nil
		}
		return err == nil, err
	}
}

// realmReloadWith asks the world for one realm reload; a character in no
// map is (false, nil) (it joins at the new node).
func realmReloadWith(w realmReloader) func(context.Context, int64) (bool, error) {
	return func(ctx context.Context, c int64) (bool, error) {
		return w.ReloadRealm(ctx, port.CharacterID(c))
	}
}

// realmNodeAdapter lets the GM service call the realm service; refusals
// are re-expressed as port errors with the same code.
type realmNodeAdapter struct{ svc *realm.GMNodeService }

func (r realmNodeAdapter) SetTestRealmNode(ctx context.Context, by port.GMCaller, req *pb.SetTestRealmNodeRequest) (*pb.SetTestRealmNodeResponse, error) {
	resp, err := r.svc.Set(ctx, by.Operator, req)
	var ge *realm.GMError
	if errors.As(err, &ge) {
		return nil, port.Errorf(ge.Code, "%s", ge.Detail)
	}
	return resp, err
}
