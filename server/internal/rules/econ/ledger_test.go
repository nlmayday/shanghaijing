package econ

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func TestParamsValidate(t *testing.T) {
	if err := loadParams(t).Validate(); err != nil {
		t.Fatal(err)
	}
}

// Master table §11 "800r 来源合计": five stone sources add to 800r; with the
// elite account at its expected value the total is 752r.
func TestStoneSourcesTotal800r(t *testing.T) {
	p := loadParams(t)
	want := map[build.RealmID]int64{"lianqi": 800, "zhuji": 1131, "jindan": 1600, "yuanying": 2262, "huashen": 3200}
	for _, r := range p.Realms {
		l, err := Ledger(p, r.Realm)
		if err != nil {
			t.Fatal(err)
		}
		if l.StoneCapR != 800 || l.StoneExpectedR != 752 {
			t.Errorf("%s: cap %dr expected %dr", r.Realm, l.StoneCapR, l.StoneExpectedR)
		}
		if l.StoneCapAbs != want[r.Realm] { // floor(800 × r)
			t.Errorf("%s: absolute cap %d, want %d", r.Realm, l.StoneCapAbs, want[r.Realm])
		}
	}
	if _, err := Ledger(p, "nope"); err == nil {
		t.Error("unknown realm accepted")
	}
}

// R_i has four components; a 0.5R bundle halves each one; components are
// separate fields and never convert into each other.
func TestRewardVector(t *testing.T) {
	p := loadParams(t)
	r, err := StandardR(p, "lianqi")
	if err != nil {
		t.Fatal(err)
	}
	want := RewardVector{Cultivation: 250000, SpiritStone: 100000, Material: 5000, Equipment: 500}
	if r != want {
		t.Errorf("R(lianqi) = %+v, want %+v", r, want)
	}
	half := r.Scale(1, 2)
	if half != (RewardVector{Cultivation: 125000, SpiritStone: 50000, Material: 2500, Equipment: 250}) {
		t.Errorf("0.5R = %+v", half)
	}
	if r != want {
		t.Error("Scale mutated its receiver")
	}
	zj, _ := StandardR(p, "zhuji")
	if zj.SpiritStone != 141421 || zj.Cultivation != 500000 { // floor(100√2 × 1000)
		t.Errorf("R(zhuji) = %+v", zj)
	}
	hs, _ := StandardR(p, "huashen")
	if hs != (RewardVector{Cultivation: 4000000, SpiritStone: 400000, Material: 5000, Equipment: 500}) {
		t.Errorf("R(huashen) = %+v", hs)
	}
}

// The four non-normal cultivation accounts add to 25% of S; catchup, offline
// and pass are independent and not part of the 25%.
func TestCultivationSubAccounts(t *testing.T) {
	p := loadParams(t)
	l, err := Ledger(p, "jindan")
	if err != nil {
		t.Fatal(err)
	}
	if l.CultNormalShare != 7500 || l.CultOtherCap != 2500 || l.CultNormalShare+l.CultOtherCap != num.BPSScale {
		t.Errorf("normal %d other %d", l.CultNormalShare, l.CultOtherCap)
	}
	if l.CultOtherExpected != 1700 { // elite at its expected 0.04S
		t.Errorf("other expected %d", l.CultOtherExpected)
	}
	ind := map[AccountID]bool{}
	for _, a := range l.Independent {
		ind[a] = true
	}
	if len(ind) != 3 || !ind["CULT-CATCHUP"] || !ind["CULT-OFFLINE"] || !ind["CULT-PASS"] {
		t.Errorf("independent accounts %v", l.Independent)
	}
}

// Quest sub-accounts plus the reserve add to the cap in both tiers:
// 56r / 0.060S / 2 份 (lianqi) and 56r / 0.060S / 3 份 (zhuji and above).
func TestQuestSubAccountTiers(t *testing.T) {
	p := loadParams(t)
	cases := map[build.RealmID]int64{"lianqi": 2000, "zhuji": 3000, "huashen": 3000}
	for realm, mat := range cases {
		l, err := Ledger(p, realm)
		if err != nil {
			t.Fatal(err)
		}
		if l.QuestTotal.StoneR != 56 || l.QuestTotal.Cult != 600 || l.QuestTotal.MaterialMilli != mat {
			t.Errorf("%s quest total %+v", realm, l.QuestTotal)
		}
		if len(l.QuestSubs) != 5 {
			t.Errorf("%s quest subs %d", realm, len(l.QuestSubs))
		}
	}
	broken := loadParams(t)
	broken.QuestTiers[1].Subs[0].StoneR++
	if err := broken.Validate(); err == nil {
		t.Error("Validate accepted a quest tier off its 56r cap")
	}
}

// Actual quest occupancy per realm matches master table §3.4 row by row,
// and the node 1, 8, 20 absolute checks hold.
func TestQuestOccupancyMatchesDesign(t *testing.T) {
	p := loadParams(t)
	items := map[build.RealmID][]ContentItem{}
	for _, r := range readRows(t, "testdata/quest_occupancy.txt") {
		if r[0] != "item" {
			continue
		}
		realm := build.RealmID(r[1])
		items[realm] = append(items[realm], ContentItem{Sub: SubBudgetID(r[2]),
			Vector:       RewardVector{SpiritStone: atoi(t, r[3]) * 1000, Cultivation: atoi(t, r[4]) * 1000, Material: atoi(t, r[5])},
			PerHourMilli: atoi(t, r[6])})
	}
	occ := map[build.RealmID]Occupancy{}
	for realm, its := range items {
		o, err := QuestOccupancy(p, realm, its)
		if err != nil {
			t.Fatalf("%s: %v", realm, err)
		}
		if !o.WithinCaps {
			t.Errorf("%s occupancy over a sub-account cap: %v", realm, o.Violations)
		}
		occ[realm] = o
	}
	near := func(got float64, want int64, scale float64) bool {
		return math.Abs(got*scale-float64(want)) <= 1.0+1e-9
	}
	for _, r := range readRows(t, "testdata/quest_occupancy.txt") {
		switch r[0] {
		case "total":
			o := occ[build.RealmID(r[1])]
			if !near(o.Total.StoneR, atoi(t, r[2]), 100) || !near(o.Total.CultS, atoi(t, r[3]), 10000) ||
				!near(o.Total.Material, atoi(t, r[4]), 100) {
				t.Errorf("%s total %.4fr %.5fS %.3f, design %s %s %s", r[1], o.Total.StoneR, o.Total.CultS, o.Total.Material, r[2], r[3], r[4])
			}
		case "node":
			realm := realmOfNode(t, p, build.Node(atoi(t, r[1])))
			o := occ[realm]
			if !near(o.Total.Stone, atoi(t, r[2]), 100) || !near(o.Total.Cultivation, atoi(t, r[3]), 100) ||
				!near(o.Total.Material, atoi(t, r[4]), 100) {
				t.Errorf("node %s: %.2f %.2f %.2f", r[1], o.Total.Stone, o.Total.Cultivation, o.Total.Material)
			}
			l, _ := Ledger(p, realm)
			if !near(l.QuestCapAbs.Stone, atoi(t, r[5]), 100) || !near(l.QuestCapAbs.Cultivation, atoi(t, r[6]), 1) ||
				!near(l.QuestCapAbs.Material, atoi(t, r[7]), 100) {
				t.Errorf("node %s caps %+v", r[1], l.QuestCapAbs)
			}
			if o.Total.Stone > l.QuestCapAbs.Stone || o.Total.Cultivation > l.QuestCapAbs.Cultivation || o.Total.Material > l.QuestCapAbs.Material {
				t.Errorf("node %s over quest cap", r[1])
			}
		}
	}
}

func realmOfNode(t *testing.T, p Params, n build.Node) build.RealmID {
	t.Helper()
	for _, r := range p.Realms {
		if n >= r.FirstNode && n <= r.LastNode {
			return r.Realm
		}
	}
	t.Fatalf("node %d has no realm", n)
	return ""
}

func questBundle(id string, realm build.RealmID, sub SubBudgetID, v RewardVector) Bundle {
	return Bundle{ID: id, BudgetID: "BUD-QUEST/CULT-QUEST", QuestSub: sub, Realm: realm, Vector: v,
		ExpectedEligibleAccounts: 1000, ExpectedClaimRate: 8500}
}

func violated(r CheckResult, view View, c Component) bool {
	for _, v := range r.Violations {
		if v.View == view && v.Component == c {
			return true
		}
	}
	return false
}

// CheckBundle: any component over its cap rejects the bundle; spare room in
// other components never offsets it; account-hour and server views are
// summed separately.
func TestCheckBundle(t *testing.T) {
	p := loadParams(t)
	state := NewLedgerState(map[build.RealmID]int64{"lianqi": 4_000_000, "zhuji": 12_000_000})

	main := questBundle("main", "lianqi", "QUEST-MAIN", RewardVector{SpiritStone: 95000, Cultivation: 239000, Material: 3750})
	r, err := CheckBundle(p, main, state)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Accepted {
		t.Fatalf("main chapter rejected: %+v", r.Violations)
	}
	state = r.State

	t.Run("one component over, others spare", func(t *testing.T) {
		extra := questBundle("extra", "lianqi", "QUEST-MAIN", RewardVector{SpiritStone: 2000})
		r, _ := CheckBundle(p, extra, state)
		if r.Accepted || !violated(r, ViewAccount, ComponentSpiritStone) || violated(r, ViewAccount, ComponentCultivation) {
			t.Errorf("result %+v", r)
		}
		if _, ok := r.State.account[ledgerKey{realm: "lianqi", account: "BUD-QUEST/CULT-QUEST", sub: "QUEST-MAIN"}]; !ok {
			t.Error("rejected result should return the unchanged state")
		}
	})
	t.Run("cultivation over", func(t *testing.T) {
		extra := questBundle("cult", "lianqi", "QUEST-MAIN", RewardVector{Cultivation: 2000})
		r, _ := CheckBundle(p, extra, state)
		if r.Accepted || !violated(r, ViewAccount, ComponentCultivation) {
			t.Errorf("result %+v", r)
		}
	})
	t.Run("server view separately", func(t *testing.T) {
		small := NewLedgerState(map[build.RealmID]int64{"lianqi": 1_000_000})
		r, _ := CheckBundle(p, main, small)
		if r.Accepted || !violated(r, ViewServer, ComponentSpiritStone) || violated(r, ViewAccount, ComponentSpiritStone) {
			t.Errorf("result %+v", r)
		}
	})
	t.Run("repeat content at worst frequency", func(t *testing.T) {
		b := questBundle("b3", "zhuji", "QUEST-BOUNTY", RewardVector{SpiritStone: 17000, Cultivation: 100000, Material: 1000})
		b.PerHourMilli = 1500
		if r, _ := CheckBundle(p, b, state); !r.Accepted {
			t.Errorf("17 stones × 1.5 rejected: %+v", r.Violations)
		}
		b.Vector.SpiritStone = 18000 // 27 > 19√2 ≈ 26.87
		if r, _ := CheckBundle(p, b, state); r.Accepted {
			t.Error("18 stones × 1.5 accepted")
		}
	})
	t.Run("entitlement-only bundle", func(t *testing.T) {
		b := questBundle("djq101", "lianqi", SubNone, RewardVector{})
		b.EntitlementOnly = true
		if r, _ := CheckBundle(p, b, state); !r.Accepted {
			t.Errorf("zero bundle rejected: %+v", r.Violations)
		}
		b.Vector.Material = 1
		if r, _ := CheckBundle(p, b, state); r.Accepted || !violated(r, ViewAccount, ComponentMaterial) {
			t.Errorf("non-zero entitlement bundle: %+v", r)
		}
	})
	t.Run("reserve and missing fields", func(t *testing.T) {
		if r, _ := CheckBundle(p, questBundle("res", "lianqi", "RESERVE", RewardVector{SpiritStone: 1}), state); r.Accepted {
			t.Error("reserve booked")
		}
		b := questBundle("nosub", "lianqi", "", RewardVector{SpiritStone: 1})
		if _, err := CheckBundle(p, b, state); err == nil {
			t.Error("quest bundle without sub-account accepted")
		}
		b = questBundle("noacc", "lianqi", "QUEST-MAIN", RewardVector{SpiritStone: 1})
		b.ExpectedEligibleAccounts = 0
		if _, err := CheckBundle(p, b, state); err == nil {
			t.Error("bundle without expected accounts accepted")
		}
		b = Bundle{ID: "x", BudgetID: "BUD-NOPE", Realm: "lianqi", ExpectedEligibleAccounts: 1, ExpectedClaimRate: 1}
		if _, err := CheckBundle(p, b, state); err == nil {
			t.Error("unknown budget accepted")
		}
	})
	t.Run("shared material pool", func(t *testing.T) {
		social := Bundle{ID: "soc", BudgetID: "BUD-SOCIAL/CULT-SOCIAL", Realm: "lianqi",
			Vector: RewardVector{Material: 3500}, PerHourMilli: 1000, ExpectedEligibleAccounts: 1, ExpectedClaimRate: 10000}
		r, _ := CheckBundle(p, social, state) // 3.5 + 0.9375 > 4
		if r.Accepted || !violated(r, ViewAccount, ComponentMaterial) {
			t.Errorf("pool overflow accepted: %+v", r)
		}
		social.Vector.Material = 3000
		if r, _ := CheckBundle(p, social, state); !r.Accepted {
			t.Errorf("pool within cap rejected: %+v", r.Violations)
		}
	})
	t.Run("equipment component", func(t *testing.T) {
		b := questBundle("eq", "lianqi", "QUEST-SIDE", RewardVector{Equipment: 500})
		if r, _ := CheckBundle(p, b, state); r.Accepted || !violated(r, ViewAccount, ComponentEquipment) {
			t.Errorf("equipment in a quest bundle accepted: %+v", r)
		}
	})
}
