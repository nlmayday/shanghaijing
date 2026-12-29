package instance

import (
	"errors"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// P2-S07i: the acquired time is when an instance entered its owner's
// holding (bag, equipped, character or account warehouse), taken from the
// op's clock time (the executor's platform clock) and stored absolute.

var (
	acqT1 = testNow.Add(time.Minute)
	acqT2 = testNow.Add(2 * time.Minute)
	acqT3 = testNow.Add(3 * time.Minute)
)

func opAt(root string, now time.Time) *Op {
	return &Op{RequestID: "req-" + root, RootEventID: root, BusinessType: "TEST", ConfigHash: "cfg", Character: 7,
		Account: 70, Now: now, IDs: id.NewSequence(100)}
}

func wantAcquired(t *testing.T, what string, got Item, want time.Time) {
	t.Helper()
	if !got.AcquiredAt.Equal(want) {
		t.Errorf("%s: acquired at %v, want %v", what, got.AcquiredAt, want)
	}
}

// Shop purchase, quest/reward landing, starter weapon, GM test grant and
// the use refund all create straight into the bag: acquired now.
func TestAcquiredCreateInBag(t *testing.T) {
	for _, src := range []string{"STORE", "QUEST", "STARTER", "GM", "COMPENSATION"} {
		m := newMemStore()
		it, eq := memSword(10, bag(0))
		it.Source.Class = src
		got, err := Create(ctx, m, opAt("cmd:c", acqT1), it, eq)
		if err != nil {
			t.Fatal(err)
		}
		wantAcquired(t, src+" create", got, acqT1)
		wantAcquired(t, src+" stored", m.items[10], acqT1)
	}
}

// A kill drop on the ground and a reward parked in the pending claim box
// belong to nobody's holding yet: zero until they enter the bag.
func TestAcquiredCreateOutsideHolding(t *testing.T) {
	m := newMemStore()
	drop, eq := memSword(10, AtRef(LocGround, 5, 0))
	drop.Source.Class = "NATURAL"
	got, err := Create(ctx, m, opAt("drop:d1", acqT1), drop, eq)
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "ground drop", got, time.Time{})
	claim, eq2 := memSword(11, AtRef(LocPendingClaim, 6, 7))
	got, err = Create(ctx, m, opAt("cmd:r", acqT1), claim, eq2)
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "pending claim", got, time.Time{})
}

// Loot pickup (ground → bag) and the tutorial weapon (ground → pending
// claim → bag): acquired when it reaches the bag.
func TestAcquiredPickupAndClaim(t *testing.T) {
	m := newMemStore()
	drop, eq := memSword(10, AtRef(LocGround, 5, 0))
	mustCreate(t, m, drop, eq)
	got, err := Move(ctx, m, opAt("cmd:pick", acqT2), 10, 0, bag(3))
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "pickup", got, acqT2)
	wantAcquired(t, "pickup stored", m.items[10], acqT2)

	claim, eq2 := memSword(11, AtRef(LocGround, 6, 7))
	mustCreate(t, m, claim, eq2)
	got, err = Move(ctx, m, opAt("cmd:park", acqT1), 11, 0, AtRef(LocPendingClaim, 9, 7))
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "parked claim", got, time.Time{})
	got, err = Move(ctx, m, opAt("cmd:take", acqT3), 11, 1, bag(4))
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "claim taken", got, acqT3)
}

// Selling keeps the time on the escrowed row; buying it back is a new
// acquisition.
func TestAcquiredBuyback(t *testing.T) {
	m := newMemStore()
	it, eq := memSword(10, bag(0))
	if _, err := Create(ctx, m, opAt("cmd:buy", acqT1), it, eq); err != nil {
		t.Fatal(err)
	}
	got, err := Move(ctx, m, opAt("cmd:sell", acqT2), 10, 0, AtRef(LocNPCBuybackEscrow, 8, 7))
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "sold", got, acqT1)
	got, err = Move(ctx, m, opAt("cmd:back", acqT3), 10, 1, bag(2))
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "bought back", got, acqT3)
}

// Moves inside the owner's holding never change it: equip, unequip, swap,
// warehouses (character and account), rearrange, lock, split, merge of two
// held stacks.
func TestAcquiredUnchangedByOwnMoves(t *testing.T) {
	m := newMemStore()
	a, eqA := memSword(10, bag(0))
	b, eqB := memSword(11, bag(1))
	if _, err := Create(ctx, m, opAt("cmd:a", acqT1), a, eqA); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(ctx, m, opAt("cmd:b", acqT1), b, eqB); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		name string
		to   Place
	}{
		{"equip", Equipped(3, "weapon", 7)},
		{"unequip", bag(5)},
		{"char warehouse", InSlot(LocCharWarehouse, 2, "CHAR_WAREHOUSE", 0, 7)},
		{"back to bag", bag(6)},
		{"account warehouse", InAccountWarehouse(4, 0, 70)},
		{"from account warehouse", bag(7)},
	}
	for i, s := range steps {
		got, err := Move(ctx, m, opAt("cmd:m", acqT3), 10, int64(i), s.to)
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		wantAcquired(t, s.name, got, acqT1)
	}
	if _, err := Move(ctx, m, opAt("cmd:e", acqT2), 11, 0, Equipped(3, "weapon", 7)); err != nil {
		t.Fatal(err)
	}
	in, out, err := SwapIn(ctx, m, opAt("cmd:swap", acqT3), 10, 6, 11, 1)
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "swapped in", in, acqT1)
	wantAcquired(t, "swapped out", out, acqT1)
	moved, err := Rearrange(ctx, m, opAt("cmd:arr", acqT3), 1, map[int64]int{11: 9},
		map[int64]int64{11: out.Version})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range moved {
		wantAcquired(t, "rearranged", it, acqT1)
	}
	if len(moved) != 1 {
		t.Fatalf("rearranged %d", len(moved))
	}
	got, err := SetLocked(ctx, m, opAt("cmd:lock", acqT3), 10, m.items[10].Version, true)
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "locked", got, acqT1)
}

// Splitting a held stack inside the holding keeps the time on both parts;
// merging two held stacks keeps the target's.
func TestAcquiredSplitAndMergeHeld(t *testing.T) {
	m := newMemStore()
	s := memStack(20, 10, 0)
	if _, err := Create(ctx, m, opAt("cmd:s", acqT1), s, nil); err != nil {
		t.Fatal(err)
	}
	src, child, err := Split(ctx, m, opAt("cmd:split", acqT2), 20, 0, 4, 21, bag(1))
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "split source", src, acqT1)
	wantAcquired(t, "split child", child, acqT1)
	_, dst, err := Merge(ctx, m, opAt("cmd:merge", acqT3), 21, child.Version, 20, src.Version, 4, 99)
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "merged held", dst, acqT1)
}

// Picking up a ground stack into an existing stack (Merge) and a shop or
// refund merge-in add newly acquired pieces: the stack's time moves.
func TestAcquiredMergeArrivals(t *testing.T) {
	m := newMemStore()
	if _, err := Create(ctx, m, opAt("cmd:s", acqT1), memStack(20, 3, 0), nil); err != nil {
		t.Fatal(err)
	}
	ground := memStack(21, 2, 0)
	ground.Place = AtRef(LocGround, 5, 0)
	mustCreate(t, m, ground, nil)
	_, dst, err := Merge(ctx, m, opAt("cmd:pick", acqT2), 21, 0, 20, 0, 2, 99)
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "pickup merge", dst, acqT2)
	got, err := MergeIn(ctx, m, opAt("cmd:buy", acqT3), 20, dst.Version, 1, 99, "STORE")
	if err != nil {
		t.Fatal(err)
	}
	wantAcquired(t, "merge in", got, acqT3)
}

// The rule itself, including the edges later phases open (mail claim,
// direct trade, market, guild warehouse) and a change of character owner.
func TestAcquiredAfterRule(t *testing.T) {
	held := bag(0)
	other := InSlot(LocBag, 5, "BAG", 0, 8)
	cases := []struct {
		name     string
		from, to Place
		want     time.Time
	}{
		{"new into bag", Place{}, held, acqT2},
		{"onto ground keeps the stored value", Place{}, AtRef(LocGround, 1, 0), acqT1},
		// 总指挥 2026-12-29：从别的角色那里经交易、邮件、市场得到的都算新获得。
		// P2 还没有这些位置迁移的边，由本表断言规则；开边时自动生效。
		{"交易: 对方背包 -> 本人背包", other, held, acqT2},
		{"交易: 对方穿戴 -> 本人背包", Equipped(6, "weapon", 8), held, acqT2},
		{"交易: 对方角色仓库 -> 本人背包", InSlot(LocCharWarehouse, 7, "CHAR_WAREHOUSE", 0, 8), held, acqT2},
		{"交易: 交易托管（对方名下）-> 本人背包", AtRef(LocDirectTradeEscrow, 1, 8), held, acqT2},
		{"交易: 交易托管（已转本人名下）-> 本人背包", AtRef(LocDirectTradeEscrow, 1, 7), held, acqT2},
		{"交易: 对方背包 -> 本人角色仓库", other, InSlot(LocCharWarehouse, 2, "CHAR_WAREHOUSE", 0, 7), acqT2},
		{"邮件: 邮件托管（寄件人名下）-> 本人背包", AtRef(LocMailEscrow, 1, 8), held, acqT2},
		{"邮件: 邮件托管（已转收件人名下）-> 本人背包", AtRef(LocMailEscrow, 1, 7), held, acqT2},
		{"邮件: 附件转入待领取 -> 本人背包", AtRef(LocPendingClaim, 1, 7), held, acqT2},
		{"市场: 市场托管（卖家名下）-> 本人背包", AtRef(LocMarketEscrow, 1, 8), held, acqT2},
		{"市场: 市场托管（已转买家名下）-> 本人背包", AtRef(LocMarketEscrow, 1, 7), held, acqT2},
		{"市场: 购买后进待领取 -> 本人背包", AtRef(LocPendingClaim, 2, 7), held, acqT2},
		{"guild warehouse", Place{Location: LocGuildWarehouse, ContainerID: 9, Slot: 0}, held, acqT2},
		{"craft output", AtRef(LocCraftEscrow, 1, 7), held, acqT2},
		{"bag to equipped", held, Equipped(3, "weapon", 7), acqT1},
		{"bag to account warehouse", held, InAccountWarehouse(4, 0, 70), acqT1},
		{"account warehouse to bag", InAccountWarehouse(4, 0, 70), held, acqT1},
		{"bag to escrow", held, AtRef(LocMailEscrow, 1, 7), acqT1},
		{"bag to consumed", held, Place{Location: LocConsumed, Slot: NoSlot, OwnerChar: 7}, acqT1},
	}
	for _, c := range cases {
		// acqT1 stands for the stored value; a non-held row's value is replaced on entry.
		if got := AcquiredAfter(c.from, acqT1, c.to, acqT2); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// AcquiredAfter only sees the receiving character, not its account, so it
// cannot tell that another account's warehouse is someone else's holding.
// That path must stay closed: a move from another account's warehouse
// straight into this character's bag is refused by checkOwnerChange.
// 如果放开这条路径，要把账号传进获得时间规则（AcquiredAfter），见 P2-S07i。
func TestAcquiredOtherAccountWarehouseToBagRefused(t *testing.T) {
	m := newMemStore()
	m.containers[6] = Container{ID: 6, Kind: "ACCOUNT_WAREHOUSE", OwnerAccount: 80, Capacity: 40}
	it, eq := memSword(10, InSlot(LocBag, 5, "BAG", 0, 8))
	mustCreate(t, m, it, eq)
	if _, err := Move(ctx, m, opAt("cmd:dep", acqT1), 10, 0, InAccountWarehouse(6, 0, 80)); err != nil {
		t.Fatalf("other character deposits into its own account warehouse: %v", err)
	}
	got, err := Move(ctx, m, opAt("cmd:take", acqT2), 10, 1, bag(0))
	if !errors.Is(err, ErrSlotInvalid) {
		t.Fatalf("other account's warehouse -> own bag: %v (acquired %v), want ErrSlotInvalid", err, got.AcquiredAt)
	}
	if m.items[10].Place.OwnerAccount != 80 || m.items[10].Version != 1 {
		t.Errorf("refused move changed the instance: %+v", m.items[10].Place)
	}
}
