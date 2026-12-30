package main

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-D09 workshop equipment part (tests first), end to end on the dev
// stores with the formal configuration: EquipTestItem runs GM_EQUIP_ITEM
// through the process's asset kernel, answers the panel before and after
// (the character is in no map: recomputed from its stored node and gear by
// the world's aggregator) and the piece's budget recheck; a resend answers
// the stored result; a formal account is refused with nothing moved.

type nopDownlink struct{}

func (nopDownlink) Send(port.ConnID, port.Outbound) error        { return nil }
func (nopDownlink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

type equipRig struct {
	*chapterRig
	svc testEquips
}

func newEquipRig(t *testing.T) *equipRig {
	t.Helper()
	f := persisttest.New(t)
	s, err := loadSettings(getenvOf(devEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := prepare(context.Background(), s, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Now().UTC().Truncate(time.Millisecond))
	k, err := newAssetKernel(p, f.Pool, clk, id.NewSequence(7_000_000), telemetry.Nop{}, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.NewService(world.Deps{Clock: clk, Downlink: nopDownlink{}, Telemetry: telemetry.Nop{}, Runtime: p.runtime,
		Equipment: newGearReader(f.Pool)})
	if err != nil {
		t.Fatal(err)
	}
	r := &chapterRig{t: t, f: f, k: k, clk: clk, char: 9201, acct: 92, class: "qmj"}
	r.newCharacter()
	svc, err := newTestEquips(p, k.exec, f.Pool, w, clk)
	if err != nil {
		t.Fatal(err)
	}
	return &equipRig{chapterRig: r, svc: svc}
}

// piece puts an unbound natural weapon into the character's bag slot 5.
func (r *equipRig) piece(itemID int64) {
	r.t.Helper()
	ctx := context.Background()
	var bag int64
	if err := r.f.Pool.QueryRow(ctx, `SELECT container_id FROM containers WHERE owner_character_id = $1 AND kind = 'BAG'`,
		r.char).Scan(&bag); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.f.Pool.Exec(ctx, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class,
		root_event_id, location, container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES ($1, 'EQUIPMENT', 'eq_lq_wpn_qm', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $2, 'BAG', 5, $3, $4, $4)`,
		itemID, bag, r.char, r.clk.Now()); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.f.Pool.Exec(ctx, `INSERT INTO equipment_instances (item_id, item_level, node, slot_id, quality_id,
		aptitude_band_id, aptitude_micro, affixes, base_share, enhance_level, rule_version, seed_branch)
		VALUES ($1, 1, 1, 'weapon', 'ling', 'normal', 1000000, '[]', 7000, 0, 'r1', 'b1')`, itemID); err != nil {
		r.t.Fatal(err)
	}
}

func (r *equipRig) setTest(test bool) {
	r.t.Helper()
	if _, err := r.f.Pool.Exec(context.Background(), `UPDATE accounts SET is_test = $1 WHERE account_id = $2`, test, r.acct); err != nil {
		r.t.Fatal(err)
	}
}

func (r *equipRig) location(itemID int64) string {
	r.t.Helper()
	var loc string
	if err := r.f.Pool.QueryRow(context.Background(), `SELECT location FROM items WHERE item_id = $1`, itemID).Scan(&loc); err != nil {
		r.t.Fatal(err)
	}
	return loc
}

func statOf(list []*pb.StatEntry, id string) int64 {
	for _, s := range list {
		if s.GetStatId() == id {
			return s.GetValue()
		}
	}
	return 0
}

func TestD09EquipTestItemOffline(t *testing.T) {
	r := newEquipRig(t)
	r.setTest(true)
	r.piece(880001)
	req := &pb.EquipTestItemRequest{CharacterId: "9201", RequestId: "eq-1", ItemId: "880001"}
	resp, err := r.svc.EquipTestItem(context.Background(), port.GMCaller{Operator: "planner-a"}, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetResult().GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || resp.GetEquipSlot() != "weapon" ||
		resp.GetInWorld() || resp.GetReplayed() || r.location(880001) != "EQUIPPED" {
		t.Fatalf("response %v, piece at %s", resp, r.location(880001))
	}
	if len(resp.GetPanelBefore()) == 0 || len(resp.GetPanelAfter()) != len(resp.GetPanelBefore()) {
		t.Fatalf("panels %v / %v", resp.GetPanelBefore(), resp.GetPanelAfter())
	}
	if b, a := statOf(resp.GetPanelBefore(), "ATK_MAX"), statOf(resp.GetPanelAfter(), "ATK_MAX"); a <= b {
		t.Errorf("ATK_MAX %d -> %d: the weapon added nothing", b, a)
	}
	if bud := resp.GetBudget(); bud == nil || bud.GetNaturalBudgetEpuMicro() <= 0 || bud.GetTotalEpuMicro() <= 0 {
		t.Errorf("budget %v", resp.GetBudget())
	}
	again, err := r.svc.EquipTestItem(context.Background(), port.GMCaller{Operator: "planner-a"}, req)
	if err != nil || !again.GetReplayed() || len(again.GetPanelBefore()) != 0 ||
		again.GetResult().GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("resend %v %v", again, err)
	}
}

func TestD09EquipTestItemFormalAccountRefused(t *testing.T) {
	r := newEquipRig(t)
	r.setTest(false)
	r.piece(880001)
	_, err := r.svc.EquipTestItem(context.Background(), port.GMCaller{Operator: "planner-a"},
		&pb.EquipTestItemRequest{CharacterId: "9201", RequestId: "eq-1", ItemId: "880001"})
	if port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT {
		t.Fatalf("formal account: %v", err)
	}
	if loc := r.location(880001); loc != "BAG" {
		t.Fatalf("piece moved to %s", loc)
	}
	ver, worn, err := itemdb.New(r.f.Pool).Loadout(context.Background(), r.char)
	if err != nil || len(worn) != 0 {
		t.Fatalf("loadout %d %v %v", ver, worn, err)
	}
	if test, _ := accountdb.New(r.f.Pool).IsTestAccount(context.Background(), r.acct); test {
		t.Fatal("account became a test account")
	}
	if _, err := r.svc.EquipTestItem(context.Background(), port.GMCaller{Operator: "planner-a"},
		&pb.EquipTestItemRequest{CharacterId: "9299", RequestId: "eq-2", ItemId: "880001"}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND {
		t.Fatalf("unknown character: %v", err)
	}
}
