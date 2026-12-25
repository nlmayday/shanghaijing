package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Quest rewards and the reward stash (P2-B14): QUEST_SUBMIT and
// PENDING_CLAIM_TAKE, the PENDING_CLAIMS view and the delivery of quests
// without a submit NPC on completion.

// bindRewards binds the reward bundles over the econ and item packages.
func bindRewards(p *prepared) (reward.Rules, error) {
	b := bind.Bind(p.snap)
	if !b.Econ.OK() || !b.Item.OK() {
		return reward.Rules{}, fmt.Errorf("reward: econ or item package did not bind: %w",
			errors.Join(b.Econ.Err, b.Item.Err))
	}
	return reward.BindRules(p.snap, b.Econ.Params, b.Item.Params)
}

// registerReward adds the reward commands; cultivation goes through the
// realm rules of this environment.
func registerReward(reg *tx.Registry, p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator,
	events telemetry.Emitter, rules reward.Rules, quests quest.Rules, growth realm.Rules) (*reward.Granter, error) {
	ledger, _, err := newLedger(p, pool, clk, ids, events)
	if err != nil {
		return nil, err
	}
	d := reward.Deps{Rules: func() reward.Rules { return rules }, Quests: quests,
		Ledger: ledger, Cultivator: growth, Tests: accountdb.New(pool)}
	if err := reward.Register(reg, d); err != nil {
		return nil, err
	}
	return registerTutorial(reg, p, d)
}

// lateExecutor is the deliverer's executor, set once the executor exists
// (the executor's events go through the deliverer's watch).
type lateExecutor struct{ e *tx.Executor }

// Execute implements reward.Executor.
func (l *lateExecutor) Execute(ctx context.Context, cmd tx.Command) tx.Reply {
	return l.e.Execute(ctx, cmd)
}

// rewardDeliverer is the world side of the deliverer's committed hook.
type rewardDeliverer interface {
	RewardDelivered(c port.CharacterID, res *pb.AssetCommandResult) error
}

// rewardDeliveredWith hands each automatic submit to the world; a
// character in no map is not an error (it reads everything on its next
// join), other refusals are logged (a lost notice changes no facts).
func rewardDeliveredWith(w rewardDeliverer, sl *slog.Logger) reward.CommittedFunc {
	return func(c int64, res *pb.AssetCommandResult) {
		err := w.RewardDelivered(port.CharacterID(c), res)
		if err != nil && port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
			sl.Warn("reward: automatic submit not shown", "character_id", c, "request_id", res.GetRequestId(), "error", err)
		}
	}
}

// newDeliverer builds the completion deliverer over a late executor.
func newDeliverer(pool *pgxpool.Pool, quests quest.Rules, clk clock.Clock, sl *slog.Logger) (*reward.Deliverer,
	*lateExecutor, error) {
	late := &lateExecutor{}
	d, err := reward.NewDeliverer(reward.DelivererDeps{Pool: pool, Executor: late, Quests: quests, Clock: clk, Log: sl})
	return d, late, err
}
