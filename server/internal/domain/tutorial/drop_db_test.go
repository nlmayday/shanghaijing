package tutorial_test

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-331（总指挥 2026-12-25）：第三步的门派武器照 14§7.2“拾取”落在玩家脚边：只有本人能捡的地面掉落，
// 走现有拾取路径；配置的时长内没捡，自动进背包，背包满进奖励暂存。实例从落地起就是 PostgreSQL 里的
// 已提交事实（items.location = GROUND，ground_drops 一行），只有一条资产事实。

var dropSpot = tutorial.Spot{MapID: "w01", MapInstance: "w01#1", XMM: 12_000, YMM: 34_000}

// claimAfter is QUEST-TUTORIAL-V1 weapon_drop_claim_ms of the formal configuration.
const claimAfter = 180 * time.Second

// killAt is the kill step's fact reported where the player stood.
func killAt() tutorial.Fact {
	f := forcedFacts[1]
	f.At = dropSpot
	return f
}

// dropTo runs the first two forced steps, the kill at dropSpot, and returns the weapon's drop.
func (v *env) dropTo(t *testing.T, c, a int64) lootplan.GroundDropRecord {
	t.Helper()
	v.enter(t, c, a)
	v.record(t, c, a, forcedFacts[0])
	st, changed := v.record(t, c, a, killAt())
	if !changed || st.Drop == nil {
		t.Fatalf("kill step: changed %v drop %v", changed, st.Drop)
	}
	return *st.Drop
}

// held counts the weapons bound to c by location (a ground instance has no owner column yet).
func (v *env) held(t *testing.T, c int64, loc string) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM items i JOIN equipment_instances e ON e.item_id = i.item_id
		WHERE i.bound_owner_id = $1 AND e.slot_id = 'weapon' AND i.location = $2`, c, loc)
}

func (v *env) pickup(t *testing.T, c int64, req string, drop int64) *pb.AssetCommandResult {
	t.Helper()
	res, err := v.loot.Pickup(context.Background(), lootplan.PickupRequest{CharacterID: c, RequestID: req, DropID: drop})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (v *env) expire(t *testing.T, drop int64) lootplan.ExpireResult {
	t.Helper()
	res, err := v.loot.Expire(context.Background(), lootplan.ExpireRequest{DropID: drop})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func code(r *pb.AssetCommandResult) pb.ErrorCode { return r.GetErrorCode() }

// 武器落在击杀时玩家的位置：归属本人、整个存续期受保护（保护到期 = 地面到期 = 落地 + 配置时长），
// 别人看得到（掉落列表里有）但捡不了；本人走拾取路径进背包；之后穿戴完成第三步。
// 来源仍是 QUEST/TUTORIAL，不经过掉落概率；账本：落地一行（TUTORIAL_REWARD），拾取一行。
func TestTutorialWeaponDropsAtFeetForItsOwnerOnly(t *testing.T) {
	v := newEnv(t, 20)
	d := v.dropTo(t, char1, acct)
	exp := t0.Add(claimAfter).UnixMilli()
	if d.MapInstance != dropSpot.MapInstance || d.PosXMM != dropSpot.XMM || d.PosYMM != dropSpot.YMM ||
		d.Owner != (lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: char1}) || d.State != lootplan.StateProtected ||
		d.ExpiresAtUnixMs != exp || d.ProtectedUntilUnixMs != exp || !d.Bound || d.Kind != lootplan.RollEquipment {
		t.Fatalf("drop %+v", d)
	}
	if v.held(t, char1, "BAG") != 0 || v.held(t, char1, "GROUND") != 1 {
		t.Fatal("weapon not on the ground")
	}
	if got := v.str(t, `SELECT source_kind || '/' || state FROM ground_drops WHERE drop_id = $1`, d.DropID); got != "TUTORIAL/PROTECTED" {
		t.Fatalf("drop row %s", got)
	}
	if got := v.str(t, `SELECT source_class || '/' || binding FROM items WHERE item_id = $1`, d.ItemID); got != "QUEST/CHARACTER" {
		t.Fatalf("weapon source/binding %s", got)
	}
	if n := v.int(t, `SELECT count(*) FROM kill_loot_audit`); n != 0 {
		t.Fatalf("%d loot draws", n)
	}
	live, err := v.loot.LiveDrops(context.Background(), dropSpot.MapInstance)
	if err != nil || len(live) != 1 || live[0].DropID != d.DropID {
		t.Fatalf("live drops %v %v", live, err)
	}
	if r := v.pickup(t, char3, "p-other", d.DropID); code(r) != pb.ErrorCode_ERROR_CODE_LOOT_PROTECTED {
		t.Fatalf("other's pickup %s %s", r.GetResult(), code(r))
	}
	ok(t, v.pickup(t, char1, "p-own", d.DropID))
	if v.held(t, char1, "BAG") != 1 || v.held(t, char1, "GROUND") != 0 {
		t.Fatal("picked weapon not in the bag")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE business_type = 'TUTORIAL_REWARD'`); n != 1 {
		t.Fatalf("%d appear rows", n)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = $1 AND business_type = 'PICKUP'`, d.ItemID); n != 1 {
		t.Fatalf("%d pickup rows", n)
	}
	if st, changed := v.record(t, char1, acct, forcedFacts[2]); !changed || st.Update.GetStep().GetStepId() != "tut_forced_skill" {
		t.Fatalf("equip step after pickup: %v %v", changed, st.Update.GetStep())
	}
}

// 到时没捡：地面计时器的到期请求把武器自动交给本人（进背包），只此一次：重复到期、本人随后的拾取都不再交付。
// 到期前的请求什么也不改。之后穿戴照样完成第三步。
func TestTutorialWeaponAutoClaimedToTheBag(t *testing.T) {
	v := newEnv(t, 20)
	d := v.dropTo(t, char1, acct)
	if r := v.expire(t, d.DropID); r.State != lootplan.StateProtected || v.held(t, char1, "GROUND") != 1 {
		t.Fatalf("early expiry %+v", r)
	}
	v.clk.Advance(claimAfter)
	r := v.expire(t, d.DropID)
	if r.State != lootplan.StatePicked || r.ClaimedBy != char1 {
		t.Fatalf("auto-claim %+v", r)
	}
	if r2 := v.expire(t, d.DropID); r2.State != lootplan.StatePicked {
		t.Fatalf("second expiry %+v", r2)
	}
	if p := v.pickup(t, char1, "p-late", d.DropID); code(p) != pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED {
		t.Fatalf("late pickup %s %s", p.GetResult(), code(p))
	}
	if v.held(t, char1, "BAG") != 1 || v.held(t, char1, "GROUND") != 0 || v.held(t, char1, "PENDING_CLAIM") != 0 {
		t.Fatal("auto-claimed weapon not in the bag exactly once")
	}
	if got := v.str(t, `SELECT state FROM ground_drops WHERE drop_id = $1`, d.DropID); got != "PICKED" {
		t.Fatalf("drop row %s", got)
	}
	if st, changed := v.record(t, char1, acct, forcedFacts[2]); !changed || st.Update.GetStep().GetStepId() != "tut_forced_skill" {
		t.Fatalf("equip step after auto-claim: %v %v", changed, st.Update.GetStep())
	}
}

// 背包满：本人拾取照现有规则拒 BAG_FULL、武器留在地上；到时自动交付进奖励暂存（14§7.2“背包满时直入教学暂存”），
// 暂存条目挂教学的奖励资格。
func TestTutorialWeaponAutoClaimFullBagGoesToStash(t *testing.T) {
	v := newEnv(t, 4)
	v.fillBag(t, char1, 4)
	d := v.dropTo(t, char1, acct)
	if r := v.pickup(t, char1, "p-full", d.DropID); code(r) != pb.ErrorCode_ERROR_CODE_BAG_FULL || v.held(t, char1, "GROUND") != 1 {
		t.Fatalf("full-bag pickup %s %s", r.GetResult(), code(r))
	}
	v.clk.Advance(claimAfter)
	if r := v.expire(t, d.DropID); r.State != lootplan.StatePicked || r.ClaimedBy != char1 {
		t.Fatalf("auto-claim %+v", r)
	}
	if v.held(t, char1, "PENDING_CLAIM") != 1 || v.held(t, char1, "BAG") != 0 || v.held(t, char1, "GROUND") != 0 {
		t.Fatal("weapon not in the reward stash")
	}
	if n := v.int(t, `SELECT count(*) FROM pending_claims c JOIN reward_entitlements e ON e.entitlement_id = c.entitlement_id
		WHERE c.character_id = $1 AND e.source_type = 'TUTORIAL'`, char1); n != 1 {
		t.Fatalf("%d stash entries of the tutorial", n)
	}
}

// 掉落存续期内重连、重复上报击杀、同一交付命令重发：不重复交付，也不丢；重连读到的仍是同一件地面掉落，
// 到时照样自动交付一次；交付后再重连不再带掉落。
func TestTutorialWeaponDropSurvivesReconnectAndRetries(t *testing.T) {
	v := newEnv(t, 20)
	d := v.dropTo(t, char1, acct)
	st := v.enter(t, char1, acct)
	if st.Drop == nil || st.Drop.DropID != d.DropID || st.Update.GetStep().GetStepId() != "tut_forced_equip" {
		t.Fatalf("reconnect: drop %v step %v", st.Drop, st.Update.GetStep())
	}
	if _, changed := v.record(t, char1, acct, killAt()); changed {
		t.Fatal("a second kill report advanced")
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE bound_owner_id = $1`, char1); n != 1 {
		t.Fatalf("%d instances after the retries", n)
	}
	if n := v.int(t, `SELECT count(*) FROM ground_drops`); n != 1 {
		t.Fatalf("%d ground drops", n)
	}
	v.clk.Advance(claimAfter)
	v.expire(t, d.DropID)
	if v.held(t, char1, "BAG") != 1 {
		t.Fatal("weapon lost")
	}
	if st := v.enter(t, char1, acct); st.Drop != nil {
		t.Fatalf("drop after the claim: %v", st.Drop)
	}
}
