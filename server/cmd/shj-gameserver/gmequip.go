package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/calc"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// The GM workshop's equipment part (P2-D09), assembled only in dev and test
// with GM debug on: GM_EQUIP_ITEM in the asset kernel and the service
// behind gmapi.TestEquipper.

// registerGMEquip adds GM_EQUIP_ITEM outside formal environments; without
// the item package (no equip either) it adds nothing.
func registerGMEquip(reg *tx.Registry, p *prepared, pool *pgxpool.Pool) error {
	if p.s.env.Formal() {
		return nil
	}
	b := bind.Bind(p.snap)
	if !b.Item.OK() {
		return nil
	}
	return inventory.RegisterGMEquip(reg, inventory.Deps{Stacks: inventory.BindTemplates(p.snap), Tests: accountdb.New(pool)},
		b.Item.Params)
}

// gearWorld is the world side of the GM equip (world.Service).
type gearWorld interface {
	GearPanel(ctx context.Context, c port.CharacterID, class build.ClassID) ([]*pb.StatEntry, bool, error)
	ReloadGear(ctx context.Context, c port.CharacterID) (bool, error)
	RefreshAssets(c port.CharacterID, kinds []pb.AssetViewKind) error
}

// testEquips serves gmapi.TestEquipper: the panel before, one server-built
// GM_EQUIP_ITEM by the GM operator, the gear reloaded on the character's
// loop, the panel after and the worn piece's budget recheck.
type testEquips struct {
	exec     *tx.Executor
	accounts *itemdb.Store
	chars    *accountdb.Store
	pieces   port.Equipment
	world    gearWorld
	items    item.Params
	clk      clock.Clock
}

func newTestEquips(p *prepared, exec *tx.Executor, pool *pgxpool.Pool, w gearWorld, clk clock.Clock) (testEquips, error) {
	b := bind.Bind(p.snap)
	if !b.Item.OK() {
		return testEquips{}, fmt.Errorf("gm equip: item package did not bind: %w", b.Item.Err)
	}
	return testEquips{exec: exec, accounts: itemdb.New(pool), chars: accountdb.New(pool), pieces: newGearReader(pool),
		world: w, items: b.Item.Params, clk: clk}, nil
}

func (q testEquips) EquipTestItem(ctx context.Context, by port.GMCaller, req *pb.EquipTestItemRequest) (*pb.EquipTestItemResponse, error) {
	char, acct, err := accountOf(ctx, q.accounts, req.GetCharacterId())
	if err != nil {
		return nil, err
	}
	ch, err := q.chars.CharacterByID(ctx, char)
	if err != nil {
		return nil, fmt.Errorf("gm equip: character %d: %w", char, err)
	}
	c, class := port.CharacterID(char), build.ClassID(ch.ClassID)
	before, _, err := q.world.GearPanel(ctx, c, class)
	if err != nil {
		return nil, err
	}
	reply, err := q.execute(ctx, by, req, char, acct)
	if err != nil {
		return nil, err
	}
	if _, err := q.world.ReloadGear(ctx, c); err != nil {
		return nil, err
	}
	if err := q.world.RefreshAssets(c, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS}); err != nil &&
		port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		return nil, err
	}
	resp := &pb.EquipTestItemResponse{Result: reply.Result, Replayed: reply.Replayed}
	if !reply.Replayed {
		resp.PanelBefore = before
	}
	if resp.PanelAfter, resp.InWorld, err = q.world.GearPanel(ctx, c, class); err != nil {
		return nil, err
	}
	if err := q.budget(ctx, c, req.GetItemId(), resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// execute runs the GM_EQUIP_ITEM command; a refusal is its code.
func (q testEquips) execute(ctx context.Context, by port.GMCaller, req *pb.EquipTestItemRequest, char, acct int64) (tx.Reply, error) {
	item, _ := strconv.ParseInt(req.GetItemId(), 10, 64)
	if item <= 0 {
		return tx.Reply{}, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "item_id is not an item ID")
	}
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_GM_EQUIP_ITEM,
		req.GetRequestId(), &pb.GmEquipItem{InstanceId: req.GetItemId(), EquipSlot: req.GetEquipSlot(), Operator: by.Operator},
		q.clk.Now())
	if err != nil {
		return tx.Reply{}, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "%v", err)
	}
	cmd.TargetIDs = []int64{item}
	reply := q.exec.Execute(ctx, cmd)
	if res := reply.Result; res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		return reply, port.Errorf(res.GetErrorCode(), "%s", res.GetResult())
	}
	return reply, nil
}

// budget fills the slot the piece is in and its budget recheck from its
// stored generation input (rules/item, the workbench's recheck).
func (q testEquips) budget(ctx context.Context, c port.CharacterID, itemID string, resp *pb.EquipTestItemResponse) error {
	p, err := q.pieces.Piece(ctx, c, itemID)
	if err != nil {
		return err
	}
	rc, err := item.Recheck(q.items, p.Input)
	if err != nil {
		return fmt.Errorf("gm equip: budget of %s: %w", itemID, err)
	}
	resp.EquipSlot, resp.Budget = p.EquipSlot, calc.BudgetOf(rc)
	return nil
}
