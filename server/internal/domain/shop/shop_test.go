package shop

import (
	"errors"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// formal holds the formal data/config, loaded once per test binary: loading
// it took 5-15 s under -race and machine load, and the package's tests
// loaded it 4 times. A Snapshot is read-only (its accessors hand out deep
// copies of rows and parameters), so the tests share one.
var formal struct {
	once sync.Once
	snap *gamedata.Snapshot
	err  error
}

func formalSnapshot(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	formal.once.Do(func() {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			formal.err = errors.New("no caller")
			return
		}
		data := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			formal.err = err
			return
		}
		l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))}
		formal.snap, formal.err = l.Load(filepath.Join(data, "config"))
	})
	if formal.err != nil {
		t.Fatal(formal.err)
	}
	return formal.snap
}

// The formal 青丘驿 shops (P2-D06) bind: 顾长林 sells tier-1 potions at 10
// (24 §3.1), 祁小锤 青石砂 at 25 (24 §3.2), both with a 5-minute undo window.
func TestFormalShopsBind(t *testing.T) {
	s, err := bind.BindShops(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"offer_qh_hp_t1": 10, "offer_qh_mp_t1": 10, "offer_qh_return": 25, "offer_qh_flare": 15,
		"offer_qh_ref_lq": 25}
	for id, price := range want {
		o, ok := s.Offer(id)
		if !ok {
			t.Fatalf("offer %s missing", id)
		}
		got, err := econ.ShopUnitPrice(o.BaseCost, o.Radicand)
		if err != nil || got != price || o.Currency != "spirit_stone" || !o.Bound {
			t.Errorf("%s: price %d %v currency %s bound %v, want %d", id, got, err, o.Currency, o.Bound, price)
		}
	}
	for _, id := range []string{"svc_qh_03_shop", "svc_qh_07_shop"} {
		sh, ok := s.Shop(id)
		if !ok || sh.Region != "qingqiu" || sh.TierSource != bind.TierRegion || sh.UndoWindow != 5*time.Minute {
			t.Errorf("%s = %+v %v", id, sh, ok)
		}
	}
}

// ISS-313c: the city pharmacy (hub, ACTIVATED_LANDMARKS) sells 归血散/回灵散
// tier 1..5 at each potion's own r_item price (24§2/§3.1), no region goods.
func TestFormalCityPharmacy(t *testing.T) {
	s, err := bind.BindShops(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	sh, ok := s.Shop("svc_sh_08_shop")
	if !ok || sh.NPC != "npc_sh_08" || sh.Region != "hub" || !sh.ByLandmarks() || sh.UndoWindow != 5*time.Minute {
		t.Fatalf("svc_sh_08_shop = %+v %v", sh, ok)
	}
	prices := []int64{10, 15, 20, 29, 40}
	if len(sh.Offers) != 10 {
		t.Fatalf("%d offers, want 10", len(sh.Offers))
	}
	for _, o := range s.Offers("svc_sh_08_shop") {
		if !o.ItemTier || o.MaxRealmTier != 5 || o.RealmTier < 1 || o.RealmTier > 5 || !o.Bound {
			t.Errorf("%s: %+v", o.ID, o)
			continue
		}
		got, err := econ.ShopUnitPrice(o.BaseCost, o.Radicand)
		if err != nil || got != prices[o.RealmTier-1] {
			t.Errorf("%s tier %d: price %d %v, want %d", o.ID, o.RealmTier, got, err, prices[o.RealmTier-1])
		}
	}
}

func TestPeriods(t *testing.T) {
	cal, err := clock.LoadCalendar(clock.DefaultZone)
	if err != nil {
		t.Fatal(err)
	}
	// 2026-12-17 is a Thursday; 04:59 local is still Wednesday's business day.
	at := time.Date(2026, 12, 16, 20, 59, 0, 0, time.UTC)
	start, next := period(cal, resetDay, at)
	if !start.Equal(time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC)) || next == nil ||
		!next.Equal(time.Date(2026, 12, 16, 21, 0, 0, 0, time.UTC)) {
		t.Errorf("day period %v → %v", start, next)
	}
	start, next = period(cal, resetWeek, at)
	if !start.Equal(time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)) || next == nil ||
		!next.Equal(time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)) {
		t.Errorf("week period %v → %v", start, next)
	}
	if start, next = period(cal, "", at); !start.Equal(permanentStart) || next != nil {
		t.Errorf("permanent period %v → %v", start, next)
	}
}

func TestPlacement(t *testing.T) {
	o := bind.ShopOffer{TemplateID: "hp", StackLimit: 10, Bound: true}
	stack := func(id int64, slot int, amount int64, class string) instance.Item {
		return instance.Item{ID: id, Kind: instance.KindStack, TemplateID: "hp", Amount: amount,
			Binding: instance.BoundToCharacter, BoundOwnerID: 11, Source: instance.Source{Class: class},
			Place: instance.InSlot(instance.LocBag, 1, "BAG", slot, 11)}
	}
	items := []instance.Item{stack(1, 0, 8, "NATURAL"), stack(2, 1, 6, storeSource)}
	if p, ok := plan(o, 11, 4, items, 4); !ok || p.into == nil || p.into.ID != 2 {
		t.Errorf("merge plan %+v %v", p, ok)
	}
	if p, ok := plan(o, 11, 4, items, 15); !ok || p.into != nil || len(p.slots) != 2 || p.slots[0] != 2 ||
		p.amounts[0] != 10 || p.amounts[1] != 5 {
		t.Errorf("new stacks plan %+v %v", p, ok)
	}
	if _, ok := plan(o, 11, 4, items, 21); ok {
		t.Error("21 pieces fit in two free slots of 10")
	}
	if r := bagRoom(o, 11, 4, items); r != 20 {
		t.Errorf("bag room %d, want 20", r)
	}
	if r := mergeRoom(o, 12, items); r != 0 {
		t.Errorf("another character's binding merges: %d", r)
	}
}

// ISS-300③: the tier rule follows the shop's tier_source, not whether its
// NPC has a region: ACTIVATED_LANDMARKS gates by the activated waystones
// (tier 1 always), REGION sells up to max_realm_tier whatever the region.
func TestTierOpen(t *testing.T) {
	city := bind.Shop{Region: "hub", TierSource: bind.TierActivatedLandmarks}
	region := bind.Shop{Region: "kunlun", TierSource: bind.TierRegion}
	t3 := bind.ShopOffer{ItemTier: true, RealmTier: 3, MaxRealmTier: 5}
	if tierOpen(city, t3, 2) || !tierOpen(city, t3, 3) || !tierOpen(region, t3, 0) {
		t.Error("tier 3 gating wrong")
	}
	if !tierOpen(bind.Shop{Region: "hub", TierSource: bind.TierRegion}, t3, 0) {
		t.Error("a REGION shop in the hub gated by waystones")
	}
	if tierOpen(bind.Shop{Region: "kunlun", TierSource: bind.TierActivatedLandmarks}, t3, 2) {
		t.Error("an ACTIVATED_LANDMARKS shop with a region not gated by waystones")
	}
	t1 := bind.ShopOffer{ItemTier: true, RealmTier: 1, MaxRealmTier: 5}
	if !tierOpen(city, t1, 0) {
		t.Error("tier 1 closed in the city without waystones")
	}
	if !tierOpen(region, bind.ShopOffer{Radicand: num.RealmQiRefining}, 0) {
		t.Error("region offer closed")
	}
}

func TestQuantityCaps(t *testing.T) {
	n, r := tightest([]quantityCap{{5, pb.QuantityCapReason_QUANTITY_CAP_REASON_LIMIT_REMAINING},
		{3, pb.QuantityCapReason_QUANTITY_CAP_REASON_WALLET}, {3, pb.QuantityCapReason_QUANTITY_CAP_REASON_BAG_SPACE}})
	if n != 3 || r != pb.QuantityCapReason_QUANTITY_CAP_REASON_WALLET {
		t.Errorf("tightest %d %s", n, r)
	}
	if unavailable(false, r) != pb.ErrorCode_ERROR_CODE_SHOP_OFFER_NOT_FOUND ||
		unavailable(true, pb.QuantityCapReason_QUANTITY_CAP_REASON_STOCK) != pb.ErrorCode_ERROR_CODE_SHOP_STOCK_EXHAUSTED ||
		unavailable(true, pb.QuantityCapReason_QUANTITY_CAP_REASON_LIMIT_REMAINING) != pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED ||
		unavailable(true, pb.QuantityCapReason_QUANTITY_CAP_REASON_BAG_SPACE) != pb.ErrorCode_ERROR_CODE_BAG_FULL {
		t.Error("unavailable codes")
	}
}
