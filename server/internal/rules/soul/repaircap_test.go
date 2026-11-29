package soul

import (
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DEC-2026-088 (02_requirements/24 §5): one repair unit costs
// min(SOUL-REPAIR-V1 price, the soul's cap); fragments are valued and use
// the cap first, then spirit stone; the rest is waived.
func TestRepairUnitCap(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		realm build.RealmID
		basis RepairCapBasis
		want  int64
	}{
		// 50% × 5% × 1000 = 25.
		{"lianqi", RepairCapBasis{Valuation: 1000, DropRate: 500, FragmentValue: 40}, 25},
		// 50% × 5% × ceil(1000 × √2) = 35.375 → 35 (floor: the remainder is waived).
		{"zhuji", RepairCapBasis{Valuation: 1000, DropRate: 500, FragmentValue: 40}, 35},
		// Bound ling at xuan: 50% × 10% × 3000 = 150 (24 §5).
		{"lianqi", RepairCapBasis{Valuation: 3000, DropRate: 1000, FragmentValue: 40}, 150},
	}
	for _, c := range cases {
		got, err := RepairUnitCap(p, c.realm, c.basis)
		if err != nil || got != c.want {
			t.Errorf("%s %+v: %d, %v; want %d", c.realm, c.basis, got, err, c.want)
		}
	}
	if _, err := RepairUnitCap(p, "lianqi", RepairCapBasis{Valuation: 0, DropRate: 500}); err == nil {
		t.Error("zero valuation accepted")
	}
	if _, err := RepairUnitCap(p, "nope", RepairCapBasis{Valuation: 1000, DropRate: 500}); err == nil {
		t.Error("unknown realm accepted")
	}
}

func TestCappedRepairCost(t *testing.T) {
	p := loadParams(t)
	fan := build.SoulInstance{Grade: "fan", SoulRealm: "lianqi", Compatibility: 85}
	ling := build.SoulInstance{Grade: "ling", SoulRealm: "lianqi", Compatibility: 85}
	cases := []struct {
		name                            string
		inst                            build.SoulInstance
		basis                           RepairCapBasis
		frag, stone, fragWaived, stWaiv int64
	}{
		// Wild fan at huang: 24 stone per unit ≤ cap 25, nothing waived (DEC-2026-112).
		{"wild fan at system minimum", fan, RepairCapBasis{Valuation: 1000, DropRate: 500, FragmentValue: 40}, 0, 48, 0, 0},
		// Cap 25 < one fragment (40): no fragment charged, 25 stone; 2 units.
		{"cap below one fragment", ling, RepairCapBasis{Valuation: 1000, DropRate: 500, FragmentValue: 40}, 0, 50, 2, 150},
		// Wild ling at huang, cap 75: one fragment (40) first, then 35 stone per unit.
		{"wild ling at huang", ling, RepairCapBasis{Valuation: 3000, DropRate: 500, FragmentValue: 40}, 2, 70, 0, 130},
		// Bound ling at xuan: 140 ≤ 150, nothing waived.
		{"bound ling", build.SoulInstance{Grade: "ling", SoulRealm: "lianqi", Compatibility: 85},
			RepairCapBasis{Valuation: 3000, DropRate: 1000, FragmentValue: 40}, 2, 200, 0, 0},
	}
	for _, c := range cases {
		r, err := CappedRepairCost(p, c.inst, CategoryWild, 15, c.basis)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if r.Units != 2 || r.Fragments != c.frag || r.SpiritStone != c.stone || r.FragmentsWaived != c.fragWaived || r.SpiritStoneWaived != c.stWaiv {
			t.Errorf("%s: %+v", c.name, r)
		}
		if per := (r.Fragments*c.basis.FragmentValue + r.SpiritStone) / r.Units; per > r.UnitCap {
			t.Errorf("%s: %d per unit over cap %d", c.name, per, r.UnitCap)
		}
		if r.List.Fragments != r.Fragments+r.FragmentsWaived || r.List.SpiritStone != r.SpiritStone+r.SpiritStoneWaived {
			t.Errorf("%s: list %+v does not split into charged and waived", c.name, r.List)
		}
	}
	if _, err := CappedRepairCost(p, fan, CategoryNatal, 10, RepairCapBasis{Valuation: 1000, DropRate: 500, FragmentValue: 40}); err == nil {
		t.Error("natal repair accepted")
	}
	if _, err := CappedRepairCost(p, fan, CategoryWild, 10, RepairCapBasis{Valuation: 1000, DropRate: num.BPS(-1), FragmentValue: 40}); err == nil {
		t.Error("negative drop rate accepted")
	}
}

// DEC-2026-090: with too few fragments the missing ones are paid in spirit
// stone at the fragment system value; fragments are taken first, tier by
// tier, and every tier stays within its own cap.
func TestPayRepairStoneTopUp(t *testing.T) {
	p := loadParams(t)
	ling := build.SoulInstance{Grade: "ling", SoulRealm: "lianqi", Compatibility: 85}
	boundLing := RepairCapBasis{Valuation: 3000, DropRate: 1000, FragmentValue: 40}
	wildLingHuang := RepairCapBasis{Valuation: 3000, DropRate: 500, FragmentValue: 40}
	cases := []struct {
		name               string
		inst               build.SoulInstance
		basis              RepairCapBasis
		held               int64
		used, topUp, stone int64
		tiers              []RepairTierCharge
	}{
		// Bound ling at xuan: 1 fragment + 100 stone per tier, cap 150.
		{"enough fragments", ling, boundLing, 5, 2, 0, 200, []RepairTierCharge{{1, 100}, {1, 100}}},
		{"one fragment short", ling, boundLing, 1, 1, 40, 240, []RepairTierCharge{{1, 100}, {0, 140}}},
		{"no fragments", ling, boundLing, 0, 0, 80, 280, []RepairTierCharge{{0, 140}, {0, 140}}},
		// Wild ling at huang: cap 75 = 1 fragment (40) + 35 stone; the
		// top-up fills each tier exactly to its cap.
		{"capped, no fragments", ling, wildLingHuang, 0, 0, 80, 150, []RepairTierCharge{{0, 75}, {0, 75}}},
	}
	for _, c := range cases {
		r, err := PayRepair(p, c.inst, CategoryWild, 15, c.basis, c.held)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if r.FragmentsUsed != c.used || r.StoneTopUp != c.topUp || r.SpiritStoneTotal != c.stone || !reflect.DeepEqual(r.Tiers, c.tiers) {
			t.Errorf("%s: used %d top-up %d stone %d tiers %v; want %d %d %d %v", c.name, r.FragmentsUsed, r.StoneTopUp, r.SpiritStoneTotal, r.Tiers, c.used, c.topUp, c.stone, c.tiers)
		}
		for i, tc := range r.Tiers {
			if v := tc.Fragments*c.basis.FragmentValue + tc.SpiritStone; v > r.UnitCap {
				t.Errorf("%s: tier %d costs %d over cap %d", c.name, i, v, r.UnitCap)
			}
		}
	}
	if _, err := PayRepair(p, ling, CategoryWild, 15, boundLing, -1); err == nil {
		t.Error("negative held fragments accepted")
	}
	if _, err := PayRepair(p, ling, CategoryWild, 15, RepairCapBasis{Valuation: 3000, DropRate: 1000}, 0); err == nil {
		t.Error("top-up without a fragment value accepted")
	}
}
