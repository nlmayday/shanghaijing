package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// GM range P2 hooks (P2-D09), assembled only in dev and test with GM debug
// on (like the test grant): the GM quest state set's asset command and
// service, the read-only character inspection, and loot sampling.

// lootProfilesTable is the table whose presence turns kill settlement on
// (world.bindLoot); without it there is nothing to sample.
const lootProfilesTable = "loot/loot_profiles"

// registerGMQuest adds GM_SET_QUEST_STATE outside formal environments.
func registerGMQuest(reg *tx.Registry, rules quest.Rules, rewards quest.RewardSnapshots, p *prepared, tests quest.TestAccounts) error {
	if p.s.env.Formal() {
		return nil
	}
	return quest.RegisterGM(reg, quest.GMDeps{Deps: quest.Deps{Rules: rules, Rewards: rewards}, Tests: tests})
}

// d09Hooks are the GM debug hooks of P2-D09; all nil in formal builds.
type d09Hooks struct {
	loot      *gmapi.LootSampler
	quests    gmapi.QuestStateSetter
	inspector gmapi.CharacterInspector
	equips    gmapi.TestEquipper
}

func (a *app) d09HooksFor(pool *pgxpool.Pool) (d09Hooks, error) {
	if a.p.s.env.Formal() || a.p.gmDisabled {
		return d09Hooks{}, nil
	}
	h := d09Hooks{quests: questStates{exec: a.assets.exec, accounts: itemdb.New(pool), pool: pool, rules: a.assets.quests,
		clk: a.clk, reload: a.world}, inspector: inspector{pool: pool, accounts: itemdb.New(pool), tests: accountdb.New(pool)}}
	if bind.Bind(a.p.snap).Item.OK() {
		eq, err := newTestEquips(a.p, a.assets.exec, pool, a.world, a.clk)
		if err != nil {
			return d09Hooks{}, err
		}
		h.equips = eq
	}
	if slices.Contains(a.p.snap.Tables(), lootProfilesTable) {
		s, err := gmapi.NewLootSampler(a.p.snap)
		if err != nil {
			return d09Hooks{}, err
		}
		h.loot = s
	}
	return h, nil
}

// questStates serves gmapi.QuestStateSetter: the character's account, the
// state before, one server-built GM_SET_QUEST_STATE command by the GM
// operator. A replay answers the stored result with an empty from_state.
type questStates struct {
	exec     *tx.Executor
	accounts *itemdb.Store
	pool     *pgxpool.Pool
	rules    quest.Rules
	clk      clock.Clock
	reload   questReloader // nil: no world (tests, tools)
}

// questReloader hands an online character its quest log again after a GM
// jump: the command runs here, not through the world, so the world's
// questCommitted hook never sees it (C16 step 13).
type questReloader interface {
	ReloadQuests(ctx context.Context, c port.CharacterID) bool
}

func (q questStates) SetTestQuestState(ctx context.Context, by port.GMCaller, req *pb.SetTestQuestStateRequest) (*pb.SetTestQuestStateResponse, error) {
	char, acct, err := accountOf(ctx, q.accounts, req.GetCharacterId())
	if err != nil {
		return nil, err
	}
	states, err := q.rules.States(ctx, q.pool, char)
	if err != nil {
		return nil, fmt.Errorf("gm quest state: states of %d: %w", char, err)
	}
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_GM_SET_QUEST_STATE,
		req.GetRequestId(), &pb.GmQuestStateSet{QuestId: req.GetQuestId(), State: req.GetState(), Operator: by.Operator},
		q.clk.Now())
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "%v", err)
	}
	reply := q.exec.Execute(ctx, cmd)
	if res := reply.Result; res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		return nil, port.Errorf(res.GetErrorCode(), "%s", res.GetResult())
	}
	resp := &pb.SetTestQuestStateResponse{Result: reply.Result, ToState: req.GetState()}
	if !reply.Replayed {
		resp.FromState = string(states[req.GetQuestId()])
		if q.reload != nil {
			q.reload.ReloadQuests(ctx, port.CharacterID(char))
		}
	}
	return resp, nil
}

// accountOf parses a character ID and finds its account; an unknown
// character is CHARACTER_NOT_FOUND.
func accountOf(ctx context.Context, accounts *itemdb.Store, id string) (int64, int64, error) {
	char, err := strconv.ParseInt(id, 10, 64)
	if err != nil || char <= 0 {
		return 0, 0, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "character_id is not a character ID")
	}
	acct, err := accounts.AccountOf(ctx, char)
	if err != nil {
		return 0, 0, fmt.Errorf("gm: account of %d: %w", char, err)
	}
	if acct == 0 {
		return 0, 0, port.Errorf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "no character %s", id)
	}
	return char, acct, nil
}

// inspector serves gmapi.CharacterInspector over the persistence readers
// (read-only; no transaction writes).
type inspector struct {
	pool     *pgxpool.Pool
	accounts *itemdb.Store
	tests    *accountdb.Store
}

var allContainers = []pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG, pb.ContainerKind_CONTAINER_KIND_QUEST_BAG,
	pb.ContainerKind_CONTAINER_KIND_EQUIPPED, pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE,
	pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE}

func (in inspector) InspectCharacter(ctx context.Context, req *pb.InspectCharacterRequest) (resp *pb.InspectCharacterResponse, err error) {
	id := req.GetCharacterId()
	if name := req.GetName(); name != "" {
		if id, err = in.byName(ctx, name); err != nil {
			return nil, err
		}
	}
	char, acct, err := accountOf(ctx, in.accounts, id)
	if err != nil {
		return nil, err
	}
	test, err := in.tests.IsTestAccount(ctx, acct)
	if err != nil {
		return nil, fmt.Errorf("gm inspect: test mark of %d: %w", acct, err)
	}
	v, err := assetview.Containers(ctx, in.pool, char, acct, allContainers)
	if err != nil {
		return nil, err
	}
	w, err := assetview.Wallets(ctx, in.pool, char, acct)
	if err != nil {
		return nil, err
	}
	v.Wallets = w.GetWallets()
	row, _, err := progressdb.Read(ctx, in.pool, char)
	if err != nil {
		return nil, err
	}
	quests, err := inspectQuests(ctx, in.pool, char)
	if err != nil {
		return nil, err
	}
	node := max(row.Node, 1)
	return &pb.InspectCharacterResponse{CharacterId: id, AccountId: strconv.FormatInt(acct, 10),
		TestAccount: test, Assets: v, Node: uint32(node), Cultivation: row.Cultivation, Quests: quests}, nil
}

// byName is the ID of the character whose current display name is name
// (exact match; display names are unique through character_names).
func (in inspector) byName(ctx context.Context, name string) (string, error) {
	var id int64
	err := in.pool.QueryRow(ctx, `SELECT character_id FROM characters WHERE display_name = $1`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", port.Errorf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "no character named %q", name)
	}
	if err != nil {
		return "", fmt.Errorf("gm inspect: character named %q: %w", name, err)
	}
	return strconv.FormatInt(id, 10), nil
}

// inspectQuests lists the live instances with their objectives, then the
// completed quests.
func inspectQuests(ctx context.Context, q questdb.Querier, char int64) ([]*pb.InspectQuest, error) {
	live, err := questdb.Live(ctx, q, char, false)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(live))
	for i, l := range live {
		ids[i] = l.ID
	}
	objs, err := questdb.Objectives(ctx, q, ids, false)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.InspectQuest, 0, len(live))
	for _, l := range live {
		iq := &pb.InspectQuest{QuestId: l.QuestID, State: l.State}
		for _, o := range objs[l.ID] {
			iq.Objectives = append(iq.Objectives, &pb.InspectObjective{ObjectiveId: o.ID, Progress: o.Progress, Target: o.Target})
		}
		out = append(out, iq)
	}
	done, err := questdb.Completed(ctx, q, char)
	if err != nil {
		return nil, err
	}
	var finished []string
	for id, ok := range done {
		if ok {
			finished = append(finished, id)
		}
	}
	slices.Sort(finished)
	for _, id := range finished {
		out = append(out, &pb.InspectQuest{QuestId: id, State: string(quest.Completed)})
	}
	return out, nil
}
