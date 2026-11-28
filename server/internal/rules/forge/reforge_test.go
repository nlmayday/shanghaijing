package forge

import (
	"reflect"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

func shenRing(t *testing.T, ip item.Params) build.EquipmentInstance {
	t.Helper()
	g := gear(1, "eq-hs-ring", "ring", 100, "shen")
	for _, a := range []struct {
		id   build.AffixID
		tier int
	}{{"aff_crit_dmg", 3}, {"aff_elite_dmg", 3}, {"aff_lifesteal", 3}} {
		v, err := item.AffixValue(ip, a.id, a.tier, 20)
		if err != nil {
			t.Fatal(err)
		}
		g.Affixes = append(g.Affixes, build.Affix{AffixID: a.id, Tier: a.tier, Value: v})
	}
	return g
}

func reforgeIn(t *testing.T, p Params, target build.EquipmentInstance, ev uint64, lock int) ReforgeInput {
	t.Helper()
	sac := gear(50, target.TemplateID, target.Slot, target.ItemLevel, target.Grade)
	sac.SetID, sac.UniqueID = target.SetID, target.UniqueID
	return ReforgeInput{RequestID: id.ID(ev), GenEventID: ev, Target: target, Sacrifice: sac, LockSlot: lock,
		Supply: plenty(t, p, target.Node, false)}
}

// The first reforge locks one affix position; at most four reforges; the
// result is pending and never raises affix count, grade or aptitude.
func TestReforgeRules(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	target := shenRing(t, ip)
	changed := false
	for i := 1; i <= 4; i++ {
		res, err := Reforge(p, ip, reforgeIn(t, p, target, uint64(i), 2), contract.PlatformStreams{})
		if err != nil || res.RejectReason != "" {
			t.Fatalf("reforge %d: %v %s", i, err, res.RejectReason)
		}
		out := res.Outputs[0]
		if out.ReforgeCount != i || out.ReforgeSlot != 2 || len(out.ReforgePending) != len(target.Affixes) ||
			!reflect.DeepEqual(out.Affixes, target.Affixes) || out.Grade != "shen" || out.Aptitude != target.Aptitude {
			t.Fatalf("reforge %d output %+v", i, out)
		}
		for k, a := range out.ReforgePending {
			if k != 1 && a != target.Affixes[k] {
				t.Fatalf("unlocked position %d changed", k+1)
			}
			if a.Tier < 3 {
				t.Fatalf("tier %d below the shen minimum", a.Tier)
			}
		}
		changed = changed || out.ReforgePending[1] != target.Affixes[1]
		ids := []build.AffixID{}
		for _, a := range out.ReforgePending {
			if slices.Contains(ids, a.AffixID) {
				t.Fatalf("duplicate family in %+v", out.ReforgePending)
			}
			ids = append(ids, a.AffixID)
		}
		c, _ := ReforgeCost(p, 20, "ring")
		if res.Costs.SpiritStone != c.Stone || len(res.MaterialOutputs) != 0 {
			t.Fatalf("costs %+v", res.Costs)
		}
		target = out
		target.ReforgePending = nil // the player keeps or accepts; either way the attempt is spent
	}
	if !changed {
		t.Error("four reforges never changed the locked affix")
	}
	res, _ := Reforge(p, ip, reforgeIn(t, p, target, 9, 2), contract.PlatformStreams{})
	if res.RejectReason == "" {
		t.Error("fifth reforge accepted")
	}
	pending := shenRing(t, ip)
	pending.ReforgePending = pending.Affixes
	if res, _ := Reforge(p, ip, reforgeIn(t, p, pending, 9, 1), contract.PlatformStreams{}); res.RejectReason == "" {
		t.Error("reforge with a pending result accepted")
	}
	if res, _ := Reforge(p, ip, reforgeIn(t, p, shenRing(t, ip), 9, 4), contract.PlatformStreams{}); res.RejectReason == "" {
		t.Error("lock position out of range accepted")
	}
	again, _ := Reforge(p, ip, reforgeIn(t, p, shenRing(t, ip), 7, 1), contract.PlatformStreams{})
	twice, _ := Reforge(p, ip, reforgeIn(t, p, shenRing(t, ip), 7, 1), contract.PlatformStreams{})
	if !reflect.DeepEqual(again, twice) {
		t.Error("reforge replay differs")
	}
}

// DEC-2026-079: the budget is checked before anything is spent. When the
// rerolled affix does not fit even at the lowest tier, the reforge is
// refused: no material or stone is taken, the target is unchanged and no
// attempt is used.
func TestReforgeOverBudgetRefusedWithoutCharge(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	target := gear(1, "eq-hs-jade", "pendant", 100, "shen")
	target.Aptitude, target.UniqueID, target.BaseShare = 9000, "test_jade_cap", 7000
	for _, id := range []build.AffixID{"aff_mp", "aff_potion", "aff_anti_crit"} {
		v, err := item.AffixValue(ip, id, 3, 20)
		if err != nil {
			t.Fatal(err)
		}
		target.Affixes = append(target.Affixes, build.Affix{AffixID: id, Tier: 3, Value: v})
	}
	for ev := uint64(1); ev <= 20; ev++ {
		in := reforgeIn(t, p, target, ev, 3)
		res, err := Reforge(p, ip, in, contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		if res.RejectReason != RejectReforgeBudget {
			t.Fatalf("event %d: reject %q, want %q", ev, res.RejectReason, RejectReforgeBudget)
		}
		if len(res.Outputs) != 0 || len(res.Costs.Materials) != 0 || res.Costs.SpiritStone != 0 {
			t.Fatalf("event %d charged or changed something: %+v", ev, res)
		}
		if !reflect.DeepEqual(res.Inputs[0], target) {
			t.Fatalf("event %d: target changed", ev)
		}
	}
}

// Sacrifice: base pieces need the same slot and realm and a grade at most
// one below the target; sets and uniques need the same template; teaching
// gear never qualifies.
func TestReforgeSacrifice(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	target := shenRing(t, ip)
	target.Grade = "bao"
	cases := []struct {
		name string
		mut  func(in *ReforgeInput)
		ok   bool
	}{
		{"same grade", func(in *ReforgeInput) {}, true},
		{"one below", func(in *ReforgeInput) { in.Sacrifice.Grade = "ling" }, true},
		{"two below", func(in *ReforgeInput) { in.Sacrifice.Grade = "fan" }, false},
		{"other slot", func(in *ReforgeInput) { in.Sacrifice = gear(50, "eq-hs-neck", "necklace", 100, "bao") }, false},
		{"other realm", func(in *ReforgeInput) { in.Sacrifice = gear(50, "eq-yy-ring", "ring", 80, "bao") }, false},
		{"lower node same realm", func(in *ReforgeInput) { in.Sacrifice = gear(50, "eq-hs-ring", "ring", 81, "bao") }, true},
		{"teaching gear", func(in *ReforgeInput) { in.Sacrifice.ProgressionEntitlement = "qr-e" }, false},
		{"set target, base sacrifice", func(in *ReforgeInput) { in.Target.SetID = "s1" }, false},
		// One affix, so the set member's 20% reserve still leaves room (DEC-2026-079 refuses over-budget rerolls).
		{"set target, same set", func(in *ReforgeInput) {
			in.Target.SetID, in.Sacrifice.SetID = "s1", "s1"
			in.Target.Affixes = in.Target.Affixes[:1]
		}, true},
		{"unique target, other unique", func(in *ReforgeInput) { in.Target.UniqueID = "u1"; in.Sacrifice.UniqueID = "u2" }, false},
	}
	for _, c := range cases {
		in := reforgeIn(t, p, target, 3, 1)
		c.mut(&in)
		res, err := Reforge(p, ip, in, contract.PlatformStreams{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if (res.RejectReason == "") != c.ok {
			t.Errorf("%s: reject %q", c.name, res.RejectReason)
		}
	}
}

// Salvage: enhancement, affixes and set do not add output; teaching gear
// yields nothing; bound gear yields bound material.
func TestSalvage(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	plain := gear(1, "eq-hs-ring", "ring", 100, "bao")
	fancy := enhanced(t, p, shenRing(t, ip), 8, false)
	fancy.Grade, fancy.SetID = "bao", "s1"
	for _, in := range []build.EquipmentInstance{plain, fancy} {
		res, err := Salvage(p, SalvageInput{Target: in})
		if err != nil || res.RejectReason != "" {
			t.Fatal(err, res.RejectReason)
		}
		if len(res.MaterialOutputs) != 1 || res.MaterialOutputs[0].Qty != 2 || res.MaterialOutputs[0].Material != "mat-ref-hs" {
			t.Errorf("salvage %+v", res.MaterialOutputs)
		}
	}
	teach := plain
	teach.ProgressionEntitlement = "qr-e"
	res, _ := Salvage(p, SalvageInput{Target: teach})
	if res.RejectReason != "" || len(res.MaterialOutputs) != 0 {
		t.Errorf("teaching gear salvage %+v", res)
	}
	bound := plain
	bound.Binding = true
	res, _ = Salvage(p, SalvageInput{Target: bound})
	if !res.MaterialOutputs[0].Binding {
		t.Error("bound gear gave unbound material")
	}
	locked := plain
	locked.ReforgePending = []build.Affix{}
	if res, _ := Salvage(p, SalvageInput{Target: locked}); res.RejectReason == "" {
		t.Error("salvage of a piece with a pending reforge accepted")
	}
}

// Material upgrade: five of the lower tier make one bound unit of the next;
// fees ceil(10 × r_target); no downward split.
func TestUpgradeMaterial(t *testing.T) {
	p := loadParams(t)
	fees := map[build.RealmID]int64{"lianqi": 10, "zhuji": 15, "jindan": 20, "yuanying": 29, "huashen": 40}
	for realm, want := range fees {
		got, err := UpgradeCost(p, realm)
		if err != nil || got != want {
			t.Errorf("UpgradeCost(%s) = %d, %v; want %d", realm, got, err, want)
		}
	}
	res, err := UpgradeMaterial(p, UpgradeInput{RequestID: 1, Inputs: []MaterialAmount{{Material: "mat-ref-lq", Qty: 5}}})
	if err != nil || res.RejectReason != "" {
		t.Fatal(err, res.RejectReason)
	}
	out := res.MaterialOutputs
	if len(out) != 1 || out[0].Material != "mat-ref-zj" || out[0].Qty != 1 || !out[0].Binding || res.Costs.SpiritStone != 15 {
		t.Errorf("upgrade %+v costs %+v", out, res.Costs)
	}
	bad := [][]MaterialAmount{
		{{Material: "mat-ref-lq", Qty: 4}},
		{{Material: "mat-ref-hs", Qty: 5}},
		{{Material: "mat-ref-lq", Qty: 3}, {Material: "mat-ref-zj", Qty: 2}},
	}
	for i, in := range bad {
		if r, _ := UpgradeMaterial(p, UpgradeInput{Inputs: in}); r.RejectReason == "" {
			t.Errorf("bad upgrade %d accepted", i)
		}
	}
}
