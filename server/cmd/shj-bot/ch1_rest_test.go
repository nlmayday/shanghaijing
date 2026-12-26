package main

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

func anywhere(geom.Pt) bool { return true }

func TestRestSpotStaysWhenNothingCanPull(t *testing.T) {
	from := geom.Pt{X: 0, Y: 0}
	hz := []hazard{{at: geom.Pt{X: 20000, Y: 0}, reach: 12000}}
	got, ok := restSpot(from, hz, anywhere)
	if !ok || got != from {
		t.Fatalf("safe spot: want stay at %v, got %v ok=%v", from, got, ok)
	}
}

// Standing in a camp, the rest spot is the nearest standable point out of
// every hazard's reach, and the same input gives the same point.
func TestRestSpotLeavesAggroDeterministically(t *testing.T) {
	from := geom.Pt{X: 0, Y: 0}
	hz := []hazard{{at: geom.Pt{X: 2000, Y: 0}, reach: 12000}, {at: geom.Pt{X: -3000, Y: 1000}, reach: 12000}}
	got, ok := restSpot(from, hz, anywhere)
	if !ok {
		t.Fatal("want a spot")
	}
	if !restSafe(got, hz) {
		t.Fatalf("%v is still inside a hazard's reach", got)
	}
	if d := math.Sqrt(float64(geom.Dist2(from, got))); d > 20000 {
		t.Fatalf("spot %v is %.0f mm away; want the nearest ring that is safe", got, d)
	}
	again, _ := restSpot(from, hz, anywhere)
	if again != got {
		t.Fatalf("not deterministic: %v then %v", got, again)
	}
}

func TestRestSpotSkipsUnstandable(t *testing.T) {
	from := geom.Pt{X: 0, Y: 0}
	hz := []hazard{{at: geom.Pt{X: 0, Y: 0}, reach: 10000}}
	westOnly := func(p geom.Pt) bool { return p.X < 0 }
	got, ok := restSpot(from, hz, westOnly)
	if !ok || got.X >= 0 || !restSafe(got, hz) {
		t.Fatalf("want a standable safe spot west, got %v ok=%v", got, ok)
	}
}

func TestRestSpotNoneWhenEverythingIsCovered(t *testing.T) {
	hz := []hazard{{at: geom.Pt{X: 0, Y: 0}, reach: restSearchMm * 3}}
	if p, ok := restSpot(geom.Pt{}, hz, anywhere); ok {
		t.Fatalf("want no spot, got %v", p)
	}
}

func TestRestAction(t *testing.T) {
	cases := []struct {
		hit, safe, found bool
		want             restAct
	}{
		{true, false, true, restFight}, // hit: fight back whatever the spot
		{true, true, true, restFight},
		{false, true, true, restStand}, // nothing can pull the bot here: stand and regenerate
		{false, false, true, restWalk}, // walk out of aggro first
		{false, false, false, restHome},
	}
	for _, c := range cases {
		if got := restAction(c.hit, c.safe, c.found); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestRestHazardsUseEachTemplatesAggro(t *testing.T) {
	d := &ch1Data{aggroMm: map[string]int64{"m1": 8000, "m_passive": 0}, maxAggroMm: 12000}
	hz := restHazards(d, []monsterSeen{{template: "m1", at: geom.Pt{X: 1}}, {template: "m_passive", at: geom.Pt{X: 2}}, {template: "?", at: geom.Pt{X: 3}}}, nil)
	want := map[int64]int64{1: 8000 + restMarginMm, 3: 12000 + restMarginMm}
	if len(hz) != len(want) {
		t.Fatalf("want %d hazards (passive monsters cannot pull), got %+v", len(want), hz)
	}
	for _, h := range hz {
		if want[h.at.X] != h.reach {
			t.Fatalf("hazard %+v: want reach %d", h, want[h.at.X])
		}
	}
}

func TestGrindAvoidsDevAndTutorialSpawns(t *testing.T) {
	d := &ch1Data{avoidTemplates: map[string]bool{"m_dev": true}, avoidZones: []hazard{{at: geom.Pt{X: 28000, Y: 80000}, reach: 11000}}}
	cases := []struct {
		tmpl string
		at   geom.Pt
		want bool
	}{
		{"m101", geom.Pt{X: 28000, Y: 80000}, true}, // the dev training point's m101
		{"m101", geom.Pt{X: 70000, Y: 50000}, false},
		{"m_dev", geom.Pt{X: 0, Y: 0}, true},
	}
	for _, c := range cases {
		if got := d.grindAvoided(c.tmpl, c.at); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestShouldDrink(t *testing.T) {
	cases := []struct {
		hp, hpMax       int64
		have            bool
		readyAt, nowMs  int64
		pending, expect bool
	}{
		{49, 100, true, 0, 1000, false, true},
		{50, 100, true, 0, 1000, false, false},    // not below the share
		{10, 100, false, 0, 1000, false, false},   // nothing to drink
		{10, 100, true, 2000, 1000, false, false}, // group cooldown
		{10, 100, true, 0, 1000, true, false},     // a use in flight
		{10, 0, true, 0, 1000, false, false},
	}
	for _, c := range cases {
		if got := shouldDrink(c.hp, c.hpMax, potionBelowPct, c.have, c.readyAt, c.nowMs, c.pending); got != c.expect {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestPotionHandlesLow(t *testing.T) {
	cases := []struct {
		name            string
		first, have     bool
		readyAt, nowMs  int64
		pending, expect bool
	}{
		{"flag off keeps resting", false, true, 0, 1000, false, false},
		{"potion ready", true, true, 0, 1000, false, true},
		{"no potion in the bag", true, false, 0, 1000, false, false},
		{"cooldown running", true, true, 2000, 1000, false, false},
		{"use in flight counts as handled", true, true, 2000, 1000, true, true},
		{"cooldown just ended", true, true, 1000, 1000, false, true},
	}
	for _, c := range cases {
		if got := potionHandlesLow(c.first, c.have, c.readyAt, c.nowMs, c.pending); got != c.expect {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestDrinkThreshold(t *testing.T) {
	// potion-first drinks up to the rest threshold when it is higher
	if got := drinkThreshold(50, 60, true); got != 60 {
		t.Errorf("first, rest 60: %d", got)
	}
	if got := drinkThreshold(60, 40, true); got != 60 {
		t.Errorf("first, potion 60 rest 40: %d", got)
	}
	if got := drinkThreshold(50, 60, false); got != 50 {
		t.Errorf("flag off: %d", got)
	}
	// custom threshold through shouldDrink
	if !shouldDrink(59, 100, 60, true, 0, 1000, false) || shouldDrink(60, 100, 60, true, 0, 1000, false) {
		t.Error("threshold 60")
	}
}

func TestRestShare(t *testing.T) {
	r := newCh1Recorder(time.Unix(1000, 0))
	r.rest.RestTime = 30 * time.Second
	if got := restSharePct(r.rest.RestTime, 120*time.Second); got != 25 {
		t.Errorf("share %v", got)
	}
	if restSharePct(time.Second, 0) != 0 {
		t.Error("zero total")
	}
	md := r.restMarkdown(true, 120*time.Second)
	if !strings.Contains(md, "占总时间 25.0%") {
		t.Errorf("markdown lacks share: %s", md)
	}
}

func TestBuyQuantity(t *testing.T) {
	cases := []struct {
		have, stock int64
		maxQty      uint32
		wallet      int64
		unit        int64
		want        int64
	}{
		{0, 5, 30, 100, 10, 5},
		{1, 5, 30, 100, 10, 4},
		{0, 5, 30, 25, 10, 2}, // what the wallet affords
		{0, 5, 3, 100, 10, 3}, // the server's cap (daily limit)
		{5, 5, 30, 100, 10, 0},
		{0, 5, 30, 100, 0, 0}, // no price seen
	}
	for _, c := range cases {
		if got := buyQuantity(c.have, c.stock, c.maxQty, c.wallet, c.unit); got != c.want {
			t.Errorf("%+v: got %d", c, got)
		}
	}
}

func TestPotionStacksAndWalletFromViews(t *testing.T) {
	c := newCh1State()
	c.applyViews(&pb.AssetViewSync{Full: true,
		Stacks: []*pb.StackView{
			{StackId: "s1", TemplateId: "item_hp_potion_t1", Amount: 2, Location: pb.ItemLocation_ITEM_LOCATION_BAG},
			{StackId: "s2", TemplateId: "item_hp_potion_t1", Amount: 3, Location: pb.ItemLocation_ITEM_LOCATION_CHAR_WAREHOUSE},
			{StackId: "s3", TemplateId: "mat_x", Amount: 9, Location: pb.ItemLocation_ITEM_LOCATION_BAG},
		},
		Wallets: []*pb.WalletView{{CurrencyId: serverStoneID, Balance: 40, Reserved: 5}}})
	st, n := c.potionStack(map[string]int{"item_hp_potion_t1": 1})
	if st == nil || st.GetStackId() != "s1" || n != 2 {
		t.Fatalf("want bag stack s1 with 2, got %v %d", st, n)
	}
	if w, ok := c.wallet(serverStoneID); !ok || w != 35 {
		t.Fatalf("want spendable 35, got %d %v", w, ok)
	}
	c.applyViews(&pb.AssetViewSync{RemovedItemIds: []string{"s1"}})
	if _, n := c.potionStack(map[string]int{"item_hp_potion_t1": 1}); n != 0 {
		t.Fatalf("removed stack still counted: %d", n)
	}
}

// Kill attribution: the distinct attackers between the bot's first hit
// and the kill, plus the chase/away time the bot adds while it fights.
func TestKillAttribution(t *testing.T) {
	c := newCh1State()
	c.self = 5
	c.tmpl[9], c.tmpl[10] = "m101", "m101"
	t0 := time.Unix(100, 0)
	c.applyEvent(dmg(5, 9, "a0", 10), t0)
	c.applyEvent(dmg(9, 5, "n01_bite", 3), t0.Add(time.Second))
	c.applyEvent(dmg(10, 5, "n01_bite", 3), t0.Add(2*time.Second))
	c.applyEvent(dmg(10, 5, "n01_bite", 3), t0.Add(3*time.Second))
	c.killAcc(9).chase += 2 * time.Second
	c.killAcc(9).away += time.Second
	c.engaged[9] = t0.Add(-1500 * time.Millisecond)
	c.applyEvent(&pb.WorldEvent{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{EntityId: 9, KillerEntityId: 5}}}, t0.Add(4*time.Second))
	ev := c.takeEvents()
	if len(ev) != 1 || ev[0].kill != "m101" {
		t.Fatalf("want one kill event, got %+v", ev)
	}
	k := ev[0]
	if k.attackers != 2 || k.chase != 2*time.Second || k.away != time.Second || k.approach != 1500*time.Millisecond {
		t.Fatalf("attribution: %+v", k)
	}
	if _, ok := c.acc[9]; ok {
		t.Fatal("accumulator not cleared after the kill")
	}
}

func TestRecorderRestPotionAndKillBreakdown(t *testing.T) {
	now := time.Unix(1000, 0)
	r := newCh1Recorder(now)
	r.restBegan(now)
	r.restInterrupted()
	r.restEnded(now.Add(20 * time.Second))
	r.restBegan(now.Add(30 * time.Second))
	r.restEnded(now.Add(40 * time.Second))
	r.potionUsed()
	r.potionBought(5, 50)
	for i, d := range []time.Duration{4, 5, 6, 20} {
		r.record(ch1Event{at: now, kill: "m101", killDur: d * time.Second, timed: true, chase: time.Duration(i) * time.Second, attackers: 1 + i/3})
	}
	md := r.restMarkdown(true, time.Minute) + r.extraMarkdown()
	for _, want := range []string{"休息 2 次", "0:30", "被打断 1 次", "用药 1 瓶", "买药 1 次共 5 瓶", "花灵石 50", "买药被拒 0 次", "击杀用时拆分", "m101"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	if !strings.Contains(r.restMarkdown(false, time.Minute), "没有可用的回血药") {
		t.Error("no-potion run must say so")
	}
}

// The real chapter data: the m101 aggro radius, the dev and tutorial
// spawns grinding must avoid, and the camp potion shop.
func TestBindCh1DataRestAndPotion(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	dir := filepath.Join("..", "..", "..", "data")
	e, err := loadEnv(dir, "w01")
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadCh1Data(dir, e.nv.m)
	if err != nil {
		t.Fatal(err)
	}
	if d.aggroMm["m101"] != 8000 || d.aggroMm["m101_tut"] != 0 {
		t.Fatalf("aggro: m101 %d m101_tut %d", d.aggroMm["m101"], d.aggroMm["m101_tut"])
	}
	if !d.avoidTemplates["m_dev_brute"] || d.avoidTemplates["m101"] {
		t.Fatalf("avoid templates: %v", d.avoidTemplates)
	}
	if !d.grindAvoided("m101", geom.Pt{X: 28000, Y: 80000}) || d.grindAvoided("m101", geom.Pt{X: 75000, Y: 58500}) {
		t.Fatal("the dev training point must be avoided, the normal band not")
	}
	if !d.avoidCircle["sp_qh_train"] || !d.avoidCircle["sp_qh_tut_fox"] || d.avoidCircle["sp_qh_a_01"] {
		t.Fatalf("avoid circles: %v", d.avoidCircle)
	}
	p := d.potion
	if p == nil || p.npc != "npc_qh_03" || p.shopID != "svc_qh_03_shop" || p.offerID != "offer_qh_hp_t1" || p.template != "item_hp_potion_t1" || p.wallet != serverStoneID {
		t.Fatalf("potion shop: %+v", p)
	}
	if d.hpPotions["item_hp_potion_t1"] != 1 {
		t.Fatalf("hp potions: %v", d.hpPotions)
	}
	// Measured: how far a resting bot walks out of every spawn point's aggro
	// from the training point and from the centre of band A.
	hz := restHazards(d, nil, e.nv.m.SpawnCircles())
	for _, from := range []geom.Pt{{X: 28000, Y: 80000}, {X: 75000, Y: 58500}} {
		spot, ok := restSpot(from, hz, e.nv.m.Standable)
		if !ok {
			t.Fatalf("no rest spot from %v", from)
		}
		t.Logf("rest spot from %s: %s, %.1f m", ptM(from), ptM(spot), math.Sqrt(float64(geom.Dist2(from, spot)))/1000)
	}
}
