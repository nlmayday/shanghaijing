package main

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

var hpPotionT1 = map[string]int{"item_hp_potion_t1": 1}

// bagWithPotions is the state after a full containers view: the bag
// (container "11") holds the potion stack s1 with n potions.
func bagWithPotions(n int64) *ch1State {
	c := newCh1State()
	c.applyViews(&pb.AssetViewSync{Full: true, KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS},
		Containers: []*pb.ContainerView{{Kind: pb.ContainerKind_CONTAINER_KIND_BAG, ContainerId: "11", Version: 1,
			Slots: []*pb.ContainerSlot{{Slot: 0, ItemId: "s1"}}}},
		Stacks: []*pb.StackView{{StackId: "s1", TemplateId: "item_hp_potion_t1", Amount: n, Version: 1, Location: pb.ItemLocation_ITEM_LOCATION_BAG}}})
	return c
}

// useResult is the views of a successful ITEM_USE as the server answers
// it (domain/inventory use → persist/assetview.Containers): full = false,
// the bag container with its occupied slots and their stacks, no
// removed_item_ids; a used-up stack simply is no longer in a slot.
func useResult(left int64) *pb.AssetViewSync {
	bag := &pb.ContainerView{Kind: pb.ContainerKind_CONTAINER_KIND_BAG, ContainerId: "11", Version: 2}
	v := &pb.AssetViewSync{Containers: []*pb.ContainerView{bag}}
	if left > 0 {
		bag.Slots = []*pb.ContainerSlot{{Slot: 0, ItemId: "s1"}}
		v.Stacks = []*pb.StackView{{StackId: "s1", TemplateId: "item_hp_potion_t1", Amount: left, Version: 2, Location: pb.ItemLocation_ITEM_LOCATION_BAG}}
	}
	return v
}

// The two MQ102 potions: the first use leaves one, the second empties the
// bag even though the result names no removed item.
func TestUseResultsEmptyTheBag(t *testing.T) {
	c := bagWithPotions(2)
	c.applyViews(useResult(1))
	if _, n := c.potionStack(hpPotionT1); n != 1 {
		t.Fatalf("after the first use: %d potions, want 1", n)
	}
	c.applyViews(useResult(0))
	if st, n := c.potionStack(hpPotionT1); n != 0 || st != nil {
		t.Fatalf("after the last use: %d potions (stack %v), want none", n, st)
	}
}

// Regression: once the last potion is gone, potion-first no longer stands
// in for resting and a hurt bot starts its rest.
func TestRestStartsAfterTheLastPotion(t *testing.T) {
	b, _ := offlineCh1(t)
	b.d.hpPotions, b.potionFirst = hpPotionT1, true
	b.c = bagWithPotions(1)
	b.c.hpMax, b.s.st.hp = 1000, 300
	b.c.applyViews(useResult(0))
	now := time.Unix(2001, 0)
	if _, n := b.c.potionStack(hpPotionT1); n != 0 {
		t.Fatalf("have %d, want 0", n)
	}
	if b.potionHandlesLow(now) {
		t.Fatal("no potion left: potion-first must not stand in for resting")
	}
	if !b.rest(now) {
		t.Fatal("30% HP and no potion: the bot must rest")
	}
}

// staleBot believes it holds a potion the server says it does not have
// (no container membership known), with a use in flight.
func staleBot(t *testing.T) (*ch1Bot, *session, *strings.Builder) {
	t.Helper()
	b, s := offlineCh1(t)
	var logs strings.Builder
	b.log = slog.New(slog.NewTextHandler(&logs, nil))
	b.d.hpPotions, b.potionFirst = hpPotionT1, true
	b.c.applyViews(&pb.AssetViewSync{Stacks: []*pb.StackView{{StackId: "s1", TemplateId: "item_hp_potion_t1", Amount: 1, Location: pb.ItemLocation_ITEM_LOCATION_BAG}}})
	b.c.hpMax, b.s.st.hp = 1000, 300
	return b, s, &logs
}

func refuseUse(b *ch1Bot, rid string) {
	b.pendingAsset[rid] = menuCmd{op: pb.AssetOperation_ASSET_OPERATION_ITEM_USE, quest: "item_hp_potion_t1"}
	b.c.replies = append(b.c.replies, ch1Reply{requestID: rid, op: pb.AssetOperation_ASSET_OPERATION_ITEM_USE.String(),
		code: pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE})
}

// A refused use re-reads the bag and wallets at once and treats the bag as
// holding no potion until that view answers: the bot rests instead of
// retrying the same use.
func TestRefusedUseRefetchesViewsAndRests(t *testing.T) {
	b, s, _ := staleBot(t)
	now := time.Unix(2001, 0)
	b.viewAt = now // a view was just asked for: the refusal must not wait for the bag pace
	refuseUse(b, "r1")
	b.handleReplies(now)
	out := sent(s)
	if len(out) != 1 || out[0].GetAssetViewRequest() == nil {
		t.Fatalf("want one AssetViewRequest, got %v", out)
	}
	kinds := out[0].GetAssetViewRequest().GetKinds()
	if len(kinds) != 2 || kinds[0] != pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS || kinds[1] != pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS {
		t.Fatalf("want CONTAINERS and WALLETS, got %v", kinds)
	}
	later := now.Add(3 * time.Second)
	if b.potionHandlesLow(later) {
		t.Fatal("after a refusal the potion is doubted: rest instead")
	}
	b.drinkPotion(later)
	if out := sent(s); len(out) != 0 {
		t.Fatalf("no new use while the potion is doubted, got %v", out)
	}
	if !b.rest(later) {
		t.Fatal("hurt and the potion doubted: the bot must rest")
	}
	b.c.applyViews(&pb.AssetViewSync{Full: true, KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS},
		Containers: []*pb.ContainerView{{Kind: pb.ContainerKind_CONTAINER_KIND_BAG, ContainerId: "11"}}})
	if _, n := b.c.potionStack(hpPotionT1); n != 0 {
		t.Fatalf("the re-read bag is the truth: %d potions", n)
	}
}

// Five refusals in a row of the same command and code trip the breaker:
// an ERROR log, potion-first off (the bot goes on resting only), and the
// reason in the report.
func TestBreakerTripsOnRepeatedRefusals(t *testing.T) {
	b, _, logs := staleBot(t)
	now := time.Unix(2001, 0)
	for i := range breakerRefusals {
		if b.g.breaker != "" {
			t.Fatalf("tripped after %d refusals", i)
		}
		refuseUse(b, "r"+string(rune('a'+i)))
		b.handleReplies(now.Add(time.Duration(i) * 30 * time.Second))
	}
	if b.g.breaker == "" || b.potionFirst || !strings.Contains(logs.String(), "level=ERROR") {
		t.Fatalf("breaker %q potionFirst %v logs:\n%s", b.g.breaker, b.potionFirst, logs.String())
	}
	if !strings.Contains(b.g.breaker, "BAG_ITEM_NOT_USABLE") || b.rec.rest.Breaker != b.g.breaker {
		t.Fatalf("breaker reason %q, report %q", b.g.breaker, b.rec.rest.Breaker)
	}
	if md := b.rec.restMarkdown(true, time.Minute); !strings.Contains(md, "熔断") || !strings.Contains(md, "BAG_ITEM_NOT_USABLE") {
		t.Fatalf("report lacks the breaker:\n%s", md)
	}
	if b.potionHandlesLow(now.Add(time.Hour)) || !b.rest(now.Add(time.Hour)) {
		t.Fatal("after the breaker the bot rests instead of drinking")
	}
}

// A success in between resets the refusal streak.
func TestBreakerStreakResetsOnSuccess(t *testing.T) {
	b, _, _ := staleBot(t)
	now := time.Unix(2001, 0)
	for i := range 2 * breakerRefusals {
		rid := "r" + string(rune('a'+i))
		if i%(breakerRefusals-1) == 0 {
			b.pendingAsset[rid] = menuCmd{op: pb.AssetOperation_ASSET_OPERATION_ITEM_USE}
			b.c.replies = append(b.c.replies, ch1Reply{requestID: rid, op: pb.AssetOperation_ASSET_OPERATION_ITEM_USE.String(), ok: true})
		} else {
			refuseUse(b, rid)
		}
		b.handleReplies(now)
	}
	if b.g.breaker != "" {
		t.Fatalf("tripped despite successes: %q", b.g.breaker)
	}
}

// Refusals of other commands (equipping in combat) are logged as an ERROR
// once per streak but do not stop the potion policy, and repeats are not
// logged at every reply.
func TestOtherRefusalsDoNotTripThePotionBreaker(t *testing.T) {
	b, _, logs := staleBot(t)
	now := time.Unix(2001, 0)
	for i := range 2 * breakerRefusals {
		rid := "e" + string(rune('a'+i))
		b.pendingAsset[rid] = menuCmd{op: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP}
		b.c.replies = append(b.c.replies, ch1Reply{requestID: rid, op: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP.String(),
			code: pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT})
		b.handleReplies(now.Add(time.Duration(i) * time.Second))
	}
	if b.g.breaker != "" || !b.potionFirst {
		t.Fatalf("equip refusals stopped the potion policy: %q", b.g.breaker)
	}
	if n := strings.Count(logs.String(), "服务端拒绝"); n != 1 {
		t.Fatalf("want the first refusal logged, then paced; got %d lines:\n%s", n, logs.String())
	}
	if n := strings.Count(logs.String(), "level=ERROR"); n != 1 {
		t.Fatalf("want one ERROR for the streak, got %d", n)
	}
}

// More than two deaths within a minute trip the breaker too.
func TestBreakerTripsOnDeaths(t *testing.T) {
	b, _, logs := staleBot(t)
	t0 := time.Unix(2001, 0)
	b.noteDeath(t0)
	b.noteDeath(t0.Add(70 * time.Second))
	b.noteDeath(t0.Add(100 * time.Second))
	if b.g.breaker != "" {
		t.Fatalf("two deaths within a minute must not trip: %q", b.g.breaker)
	}
	b.noteDeath(t0.Add(120 * time.Second))
	if b.g.breaker == "" || b.potionFirst || !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(b.rec.rest.Breaker, "死亡") {
		t.Fatalf("breaker %q potionFirst %v logs:\n%s", b.g.breaker, b.potionFirst, logs.String())
	}
}

// The smoke line says whether drinking, restocking and resting each
// happened at least once.
func TestSmokeLine(t *testing.T) {
	now := time.Unix(1000, 0)
	r := newCh1Recorder(now)
	if md := r.restMarkdown(true, time.Minute); !strings.Contains(md, "冒烟检查：喝药 ✗ 补货 ✗ 休息 ✗") {
		t.Fatalf("empty run:\n%s", md)
	}
	r.potionUsed()
	r.potionBought(3, 30)
	r.restBegan(now)
	r.restEnded(now.Add(time.Second))
	if md := r.restMarkdown(true, time.Minute); !strings.Contains(md, "冒烟检查：喝药 ✓ 补货 ✓ 休息 ✓") {
		t.Fatalf("full run:\n%s", md)
	}
}
