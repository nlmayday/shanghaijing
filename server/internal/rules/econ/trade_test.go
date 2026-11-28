package econ

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Base trade tax: 5%, floor, at least 1; no tax on cancel, expiry or failure.
func TestTradeTax(t *testing.T) {
	p := loadParams(t)
	for amount, want := range map[int64]int64{1: 1, 19: 1, 20: 1, 21: 1, 40: 2, 1000: 50, 1019: 50} {
		got, err := TradeTax(p, amount, OutcomeFilled)
		if err != nil || got != want {
			t.Errorf("TradeTax(%d) = %d, %v; want %d", amount, got, err, want)
		}
	}
	for _, o := range []TradeOutcome{OutcomeCancel, OutcomeExpire, OutcomeFailed, OutcomeRefund} {
		if got, _ := TradeTax(p, 1000, o); got != 0 {
			t.Errorf("outcome %s taxed %d", o, got)
		}
	}
	if _, err := TradeTax(p, 0, OutcomeFilled); err == nil {
		t.Error("zero amount accepted")
	}
}

func right(t *testing.T, count int) VeinRight {
	t.Helper()
	return VeinRight{Granted: true, ProducedAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), OccupationCount: count}
}

// Region tax: base max(amount, system minimum), 8% floor at least 1; guild
// share by occupation count 1/2/3/4 = 8/6/4/2 points; seller proceeds.
func TestRegionTaxAndProceeds(t *testing.T) {
	p := loadParams(t)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		amount, sysMin int64
		count          int
		base, tax      int64
		guild, sink    int64
	}{
		{1000, 500, 1, 1000, 80, 80, 0},
		{1000, 500, 2, 1000, 80, 60, 20},
		{1000, 5000, 3, 5000, 400, 200, 200},
		{1000, 500, 4, 1000, 80, 20, 60},
		{5, 3, 1, 5, 1, 0, 1},
	}
	for _, c := range cases {
		r, err := RegionTax(p, RegionTaxInput{Amount: c.amount, SystemMin: c.sysMin, Right: right(t, c.count), At: now})
		if err != nil {
			t.Fatal(err)
		}
		if !r.Applies || r.Base != c.base || r.Tax != c.tax || r.GuildShare != c.guild || r.Sink != c.sink {
			t.Errorf("%+v: got %+v", c, r)
		}
	}
	trade, _ := TradeTax(p, 1000, OutcomeFilled)
	region, _ := RegionTax(p, RegionTaxInput{Amount: 1000, SystemMin: 500, Right: right(t, 1), At: now})
	if got := SellerProceeds(1000, trade, region); got != 870 {
		t.Errorf("proceeds %d, want 870", got)
	}
	noRight, _ := RegionTax(p, RegionTaxInput{Amount: 1000, SystemMin: 500, At: now})
	if noRight.Applies || noRight.Tax != 0 || SellerProceeds(1000, trade, noRight) != 950 {
		t.Errorf("no right: %+v", noRight)
	}
	expired := right(t, 1)
	if r, _ := RegionTax(p, RegionTaxInput{Amount: 1000, Right: expired, At: expired.ProducedAt.Add(7 * 24 * time.Hour)}); r.Applies {
		t.Error("right still applies after 7 days")
	}
	consumed := right(t, 1)
	consumed.Consumed = true
	if r, _ := RegionTax(p, RegionTaxInput{Amount: 1000, Right: consumed, At: now}); r.Applies {
		t.Error("consumed right applied twice")
	}
	dissolved := right(t, 2)
	dissolved.GuildDissolved = true
	if r, _ := RegionTax(p, RegionTaxInput{Amount: 1000, Right: dissolved, At: now}); r.GuildShare != 0 || r.Sink != 80 {
		t.Errorf("dissolved guild: %+v", r)
	}
	if _, err := RegionTax(p, RegionTaxInput{Amount: 1000, Right: right(t, 5), At: now}); err == nil {
		t.Error("occupation count 5 accepted")
	}
}

// System minimum valuation: equipment and souls × r ceil; material ceil(5r);
// fragments 40; off-table assets have no valuation.
func TestSystemMinValuation(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		a    Asset
		want int64
	}{
		{Asset{Type: AssetEquipment, Grade: "fan", Realm: "lianqi", Qty: 1}, 20},
		{Asset{Type: AssetEquipment, Grade: "bao", Realm: "zhuji", Qty: 1}, 708},       // ceil(500√2)
		{Asset{Type: AssetEquipment, Grade: "shen", Realm: "huashen", Qty: 1}, 200000}, // 50000 × 4
		{Asset{Type: AssetSoul, Grade: "ling", Realm: "zhuji", Qty: 1}, 4243},
		{Asset{Type: AssetSoul, Grade: "bao", Realm: "yuanying", Qty: 1}, 25456},
		{Asset{Type: AssetRefineMaterial, Realm: "zhuji", Qty: 3}, 24}, // ceil(5√2) = 8 each
		{Asset{Type: AssetSoulFragment, Qty: 2}, 80},
	}
	for _, c := range cases {
		v, err := SystemMinValuation(p, c.a)
		if err != nil {
			t.Fatalf("%+v: %v", c.a, err)
		}
		if !v.OnTable || v.Value != c.want {
			t.Errorf("%+v: %+v, want %d", c.a, v, c.want)
		}
	}
	off, err := SystemMinValuation(p, Asset{Type: "CONSUMABLE", Qty: 1})
	if err != nil || off.OnTable || off.Value != 0 {
		t.Errorf("off-table: %+v %v", off, err)
	}
	for _, use := range []TransferUse{UseDirectTrade, UseGuildWithdrawNonDepositor} {
		r, err := TransferTax(p, off, use)
		if err != nil || !r.Denied || r.Tax != 0 {
			t.Errorf("off-table %s: %+v %v", use, r, err)
		}
	}
	if r, _ := TransferTax(p, Valued{Value: 708, OnTable: true}, UseDirectTrade); r.Denied || r.Tax != 35 {
		t.Errorf("transfer tax on 708: %+v", r)
	}
	if r, _ := TransferTax(p, Valued{Value: 10, OnTable: true}, UseBountySettlement); r.Tax != 1 {
		t.Errorf("min transfer tax: %+v", r)
	}
	// Valuation = max(7-day median, system minimum); system minimum without samples.
	if v := Valuation(Valued{Value: 708, OnTable: true}, 1200, true); v.Value != 1200 {
		t.Errorf("median above min: %+v", v)
	}
	if v := Valuation(Valued{Value: 708, OnTable: true}, 300, true); v.Value != 708 {
		t.Errorf("median below min: %+v", v)
	}
	if v := Valuation(Valued{Value: 708, OnTable: true}, 5000, false); v.Value != 708 {
		t.Errorf("no sample: %+v", v)
	}
	if v := Valuation(off, 5000, true); v.OnTable {
		t.Error("market price must not put an off-table asset on the table")
	}
}

// Equipment multipliers multiply; enhanced equipment adds half the
// enhancement spirit stone invested.
func TestEquipmentMinValuation(t *testing.T) {
	p := loadParams(t)
	base := build.EquipmentInstance{Node: 5, Grade: "bao", Aptitude: 10000}
	cases := []struct {
		name string
		mod  func(e *build.EquipmentInstance)
		want int64
	}{
		{"plain", func(e *build.EquipmentInstance) {}, 708},
		{"set", func(e *build.EquipmentInstance) { e.SetID = "s" }, 2124},
		{"top aptitude", func(e *build.EquipmentInstance) { e.Aptitude = 13000 }, 1416},
		{"natural limit", func(e *build.EquipmentInstance) { e.Aptitude = 16000 }, 7080},
		{"unique with top aptitude", func(e *build.EquipmentInstance) { e.UniqueID = "u"; e.Aptitude = 15999 }, 4248},
		{"enhanced", func(e *build.EquipmentInstance) {
			e.EnhanceBatches = []build.EnhanceBatch{{Qty: 3, SpiritStone: 101}, {Qty: 2, SpiritStone: 50}}
		}, 784}, // 708 + ceil(151 / 2)
	}
	for _, c := range cases {
		e := base
		c.mod(&e)
		got, err := EquipmentMinValuation(p, e)
		if err != nil || got != c.want {
			t.Errorf("%s: %d, %v; want %d", c.name, got, err, c.want)
		}
	}
	if _, err := EquipmentMinValuation(p, build.EquipmentInstance{Node: 99, Grade: "bao"}); err == nil {
		t.Error("unknown node accepted")
	}
	soul, err := SoulMinValuation(p, build.SoulInstance{Grade: "xian", SoulRealm: "huashen"})
	if err != nil || soul != 108000 {
		t.Errorf("soul valuation %d %v", soul, err)
	}
}

// The valuation interface pk declares: the eight caves' collateral equals
// the system minimum of the cave's minimum qualifying grade in the cave's
// realm (02_requirements/12 §8). P0-A12 is not on main yet, so the numbers
// are the design's.
func TestCaveCollateralThroughValuer(t *testing.T) {
	v := NewValuer(loadParams(t))
	caves := []struct {
		grade build.Grade
		realm build.RealmID
		want  int64
	}{
		{"fan", "lianqi", 1000}, {"fan", "zhuji", 1415}, {"ling", "zhuji", 4243}, {"ling", "jindan", 6000},
		{"bao", "jindan", 18000}, {"bao", "yuanying", 25456}, {"xian", "huashen", 108000}, {"xian", "huashen", 108000},
	}
	for _, c := range caves {
		got, err := v.MinQualifyingSoulValuation(c.grade, c.realm)
		if err != nil || got != c.want {
			t.Errorf("%s %s: %d, %v; want %d", c.grade, c.realm, got, err, c.want)
		}
	}
	if _, err := v.MinQualifyingSoulValuation("nope", "lianqi"); err == nil {
		t.Error("unknown grade accepted")
	}
}

type slotQ struct {
	weights []num.BPS
	q       map[build.Grade]num.RatioFP
}

func itemTables(t *testing.T) slotQ {
	t.Helper()
	s := slotQ{q: map[build.Grade]num.RatioFP{}}
	for _, r := range readRows(t, "../item/testdata/slots.txt") {
		s.weights = append(s.weights, num.BPS(atoi(t, r[1])))
	}
	for _, r := range readRows(t, "../item/testdata/item.txt") {
		if r[0] == "quality" {
			s.q[build.Grade(r[1])] = num.RatioFP(atoi(t, r[3]))
		}
	}
	return s
}

// Vendor price min(2, max(1, floor(2 × weight × Q × r))) (DEC-2026-044); per
// realm the hourly sale proceeds never exceed the spirit stone the
// equipment kills lose (ECO-B07 formula part).
func TestVendorPriceAndLiability(t *testing.T) {
	p := loadParams(t)
	tab := itemTables(t)
	if got, _ := VendorPrice(p, 2500, tab.q["shen"], "huashen"); got != 2 { // formula 3, capped
		t.Errorf("huashen shen weapon %d", got)
	}
	if got, _ := VendorPrice(p, 700, tab.q["fan"], "lianqi"); got != 1 { // formula 0, floor 1
		t.Errorf("lianqi fan pendant %d", got)
	}
	if got, _ := VendorPrice(p, 2500, tab.q["ling"], "huashen"); got != 2 {
		t.Errorf("huashen ling weapon %d", got)
	}
	wantSale := map[build.RealmID]float64{"lianqi": 3, "zhuji": 3, "jindan": 3, "yuanying": 3, "huashen": 3.15}
	wantLoss := map[build.RealmID]float64{"lianqi": 3, "zhuji": 5, "jindan": 6, "yuanying": 9, "huashen": 12}
	for _, r := range p.Realms {
		h, err := VendorHourly(p, r.Realm, tab.weights, tab.q)
		if err != nil {
			t.Fatal(err)
		}
		if d := h.Sale.Float64() - wantSale[r.Realm]; d > 1e-9 || d < -1e-9 {
			t.Errorf("%s hourly sale %v, want %v", r.Realm, h.Sale, wantSale[r.Realm])
		}
		if d := h.KillLoss.Float64() - wantLoss[r.Realm]; d > 1e-9 || d < -1e-9 {
			t.Errorf("%s hourly kill loss %v, want %v", r.Realm, h.KillLoss, wantLoss[r.Realm])
		}
		if h.Sale.Cmp(h.KillLoss) > 0 || !h.WithinLoss {
			t.Errorf("%s sale above loss", r.Realm)
		}
	}
}

// Risk expectation example of 02_requirements/11 §10: cost 120, net 580;
// collateral entry swaps the soul value for the collateral.
func TestRiskEV(t *testing.T) {
	p := loadParams(t)
	in := RiskInput{Gross: 800, Supply: 100, DeathRate: 2000, SoulDropRate: 500, QualifyingSoulValue: 10000, RepairCost: 100}
	r, err := RiskEV(p, in)
	if err != nil {
		t.Fatal(err)
	}
	if !r.RiskCost.Equal(NewAmount(120, 1)) || !r.Net.Equal(NewAmount(580, 1)) {
		t.Errorf("risk %v net %v", r.RiskCost, r.Net)
	}
	in.Collateral, in.CollateralAmount = true, 1000
	r, _ = RiskEV(p, in)
	if !r.RiskCost.Equal(NewAmount(30, 1)) { // 0.2 × (0.05 × 1000 + 100)
		t.Errorf("collateral risk %v", r.RiskCost)
	}
	if _, err := RiskEV(p, RiskInput{DeathRate: 10001}); err == nil {
		t.Error("death rate above 100% accepted")
	}
}

// Lianqi baseline hand calculation (100 players, 2 h/day) of
// 02_requirements/11 §9.
func TestLianqiBaseline(t *testing.T) {
	p := loadParams(t)
	b, err := Baseline(p, BaselineInput{Players: 100, HoursPerDay: 2, Realm: "lianqi"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Kills != 30000 || b.Equipment != 600 || b.Materials != 6000 {
		t.Errorf("baseline %+v", b)
	}
	want := map[build.Grade]int64{"fan": 360, "ling": 228, "bao": 12}
	for _, g := range b.EquipmentByGrade {
		if g.Amount != want[g.Grade] {
			t.Errorf("grade %s: %d, want %d", g.Grade, g.Amount, want[g.Grade])
		}
	}
	if b.SoulsMilli != 30000 || b.StoneDirect != 119400 || b.StoneNormalCap != 120000 || b.StoneAllSourcesCap != 160000 {
		t.Errorf("baseline %+v", b)
	}
}
