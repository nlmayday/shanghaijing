package loot_test

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func (v *env) expire(t *testing.T, drop int64) lootplan.ExpireResult {
	t.Helper()
	res, err := v.svc.Expire(context.Background(), lootplan.ExpireRequest{DropID: drop, ExpiresAtUnixMs: t0.Add(ttl).UnixMilli()})
	if err != nil {
		t.Fatalf("expire %d: %v", drop, err)
	}
	return res
}

// Expiry: before expires_at (commit time) it reports the live state and
// changes nothing; at expiry the instance is DESTROYED and the drop
// EXPIRED; a resend reports EXPIRED again.
func TestExpireDestroysAtExpiry(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(4000, charA))
	if r := v.expire(t, equipDrop(4000)); r.State != lootplan.StateProtected || r.ClosedAtUnixMs != 0 {
		t.Fatalf("early expire %+v", r)
	}
	v.clk.Advance(protect)
	if r := v.expire(t, equipDrop(4000)); r.State != lootplan.StatePublic {
		t.Fatalf("after protection %+v", r)
	}
	v.clk.Advance(ttl)
	at := v.clk.Now().UnixMilli()
	r := v.expire(t, equipDrop(4000))
	if r.State != lootplan.StateExpired || r.ClosedAtUnixMs != at || r.DropID != equipDrop(4000) {
		t.Fatalf("expire %+v", r)
	}
	if l := v.str(t, `SELECT location FROM items WHERE item_id = $1`, equipItem(4000)); l != "DESTROYED" {
		t.Errorf("instance %s", l)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = $1 AND event_type = 'DESTROYED'`, equipItem(4000)); n != 1 {
		t.Errorf("destroyed ledger rows %d", n)
	}
	v.clk.Advance(ttl)
	if again := v.expire(t, equipDrop(4000)); again != r {
		t.Errorf("resend %+v, want %+v", again, r)
	}
	if n := len(v.events.named("asset.instance.destroyed")); n != 1 {
		t.Errorf("destroyed events %d", n)
	}
	wantPick(t, v.pick(t, pickReq(charA, "p-1", equipDrop(4000))), equipDrop(4000), pb.AssetResult_ASSET_RESULT_REJECTED,
		pb.ErrorCode_ERROR_CODE_LOOT_EXPIRED)
	_, err := v.svc.Expire(context.Background(), lootplan.ExpireRequest{DropID: 999_999})
	var ref *loot.Refusal
	if !errors.As(err, &ref) || ref.Code != pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND {
		t.Errorf("unknown drop: %v", err)
	}
}

// Expiry racing a pickup on the same drop: only one branch wins, and both
// answers name the winner. The pickup's commit time is before the expiry,
// the expiry's at it, so either may win.
func TestExpireRacesPickup(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.clk.Advance(ttl) // the expiry runs at expires_at; pickups commit at t0
	for round := range 8 {
		d := uint64(4100 + round)
		v.settle(t, plan(d, charA))
		var wg sync.WaitGroup
		var pick *pb.AssetCommandResult
		var exp lootplan.ExpireResult
		wg.Go(func() { pick = v.pick(t, pickReq(charA, "race-"+strconv.Itoa(round), equipDrop(d))) })
		wg.Go(func() { exp = v.expire(t, equipDrop(d)) })
		wg.Wait()
		state := v.str(t, `SELECT state FROM ground_drops WHERE drop_id = $1`, equipDrop(d))
		loc := v.str(t, `SELECT location FROM items WHERE item_id = $1`, equipItem(d))
		switch {
		case pick.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS:
			if exp.State != lootplan.StatePicked || state != "PICKED" || loc != "BAG" {
				t.Fatalf("round %d pickup won: expire %+v, row %s, item %s", round, exp, state, loc)
			}
		case pick.GetErrorCode() == pb.ErrorCode_ERROR_CODE_LOOT_EXPIRED:
			if exp.State != lootplan.StateExpired || state != "EXPIRED" || loc != "DESTROYED" {
				t.Fatalf("round %d expiry won: expire %+v, row %s, item %s", round, exp, state, loc)
			}
		default:
			t.Fatalf("round %d: pickup %v", round, pick)
		}
	}
}

// A failed expiry commit leaves the drop live and the instance on the ground.
func TestExpireFailedCommitLeavesNothing(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(4002, charA))
	v.clk.Advance(ttl)
	v.failTx = true
	if _, err := v.svc.Expire(context.Background(), lootplan.ExpireRequest{DropID: equipDrop(4002)}); err == nil {
		t.Fatal("failed commit reported success")
	}
	if n := v.int(t, `SELECT count(*) FROM items i JOIN ground_drops g ON g.item_id = i.item_id
		WHERE i.item_id = $1 AND i.location = 'GROUND' AND g.state = 'PROTECTED'`, equipItem(4002)); n != 1 {
		t.Fatal("failed expiry changed the drop")
	}
}

// LiveDrops lists a map instance's drops that are not closed, with what
// GroundDrop shows; expired-but-not-yet-closed drops are included.
func TestLiveDrops(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(4003, charA))
	other := plan(4004, 0)
	other.Source.MapInstance = "qingqiu#2"
	v.settle(t, withHash(other))
	wantPick(t, v.pick(t, pickReq(charA, "p-1", matDrop(4003))), matDrop(4003), pb.AssetResult_ASSET_RESULT_SUCCESS,
		pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	got, err := v.svc.LiveDrops(context.Background(), "qingqiu#1")
	if err != nil {
		t.Fatal(err)
	}
	want := lootplan.GroundDropRecord{DropID: equipDrop(4003), DeathEvent: 4003, DrawSeq: lootplan.SeqEquipment,
		Kind: lootplan.RollEquipment, ItemID: equipItem(4003), TemplateID: "eq_sword", QualityID: "ling", Amount: 1,
		MapID: "qingqiu", MapInstance: "qingqiu#1", PosXMM: 1000, PosYMM: 2000,
		Owner: lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: charA}, State: lootplan.StateProtected,
		ProtectedUntilUnixMs: t0.Add(protect).UnixMilli(), ExpiresAtUnixMs: t0.Add(ttl).UnixMilli(), MonsterEntityID: 77}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("live drops %+v, want %+v", got, want)
	}
	if got, _ := v.svc.LiveDrops(context.Background(), "qingqiu#2"); len(got) != 2 {
		t.Errorf("second instance: %d drops", len(got))
	}
}
