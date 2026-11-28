package sim

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

func gradInput(t *testing.T, chars int64) GraduationInput {
	t.Helper()
	in, err := NewGraduationInput(formalBundle(t), formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	in.Seed, in.Characters = 7, chars
	return in
}

// Ten thousand virtual characters at a fixed seed give the same result
// twice (P0-D14 测试先行 1; a smoke size under -race).
func TestGraduationDeterministic(t *testing.T) {
	in := gradInput(t, gradDetermChars)
	sc := BaseGradScenario()
	targets, err := in.Targets()
	if err != nil {
		t.Fatal(err)
	}
	a, err := GraduationCycles(in, sc, targets)
	if err != nil {
		t.Fatal(err)
	}
	b, err := GraduationCycles(in, sc, targets)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two runs with the same seed differ")
	}
	if len(a) != 7 {
		t.Fatalf("%d targets, want G1 × 5 realms, G2, G3", len(a))
	}
}

// Normal monsters only, no trade, one named slot: the simulated P50 is
// within 2% of −ln(0.5) ÷ rate from econ.SupplyRates (23 §7.1; P0-D14
// 测试先行 2).
func TestGraduationAnalyticSingleSlot(t *testing.T) {
	in := gradInput(t, 200_000)
	rates, err := econ.SupplyRates(in.Econ)
	if err != nil {
		t.Fatal(err)
	}
	sc := BaseGradScenario()
	sc.NormalOnly, sc.TradeBPS, sc.Party = true, 0, PartySolo
	for slot, rate := range map[build.SlotID]float64{"ring": rates.Slot, "weapon": rates.ClassWeapon} {
		tg := GradTarget{Band: build.BandG1, Realm: "zhuji", Kind: TargetSlot, Slot: slot}
		res, err := GraduationCycles(in, sc, []GradTarget{tg})
		if err != nil {
			t.Fatal(err)
		}
		want := math.Ln2 / rate
		if got := res[0].Items.P50; math.Abs(got-want)/want > 0.02 {
			t.Errorf("%s: simulated P50 %.3f h, analytic %.3f h", slot, got, want)
		}
	}
}

// Raising the equipment draw from 2% to 3% lists the before and after of
// the G1, G2 and G3 cycles and the stone and material flows (BG-10;
// P0-D14 测试先行 3).
func TestGraduationEquipDrawDiff(t *testing.T) {
	base := gradInput(t, gradDiffChars)
	alt := base
	alt.Loot.Tiers = append([]loot.TierProfile(nil), base.Loot.Tiers...)
	for i := range alt.Loot.Tiers {
		if alt.Loot.Tiers[i].Tier == "NORMAL" {
			alt.Loot.Tiers[i].EquipChance = 300
		}
	}
	rows, err := GraduationDiff(base, alt, BaseGradScenario())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]DiffRow{}
	for _, r := range rows {
		seen[r.Metric] = r
	}
	for _, m := range []string{"G1.lianqi.p50_hours", "G1.huashen.p50_hours", "G2.jindan.p50_hours", "G3.huashen.p50_hours",
		"G1.lianqi.spirit_stone.minted", "G2.jindan.material.minted"} {
		if _, ok := seen[m]; !ok {
			t.Errorf("diff misses %s", m)
		}
	}
	if r := seen["G1.zhuji.p50_hours"]; gradDiffDirection && !(r.After < r.Before) {
		t.Errorf("G1 zhuji P50 %v → %v, want shorter with more drops", r.Before, r.After)
	}
}

// The enhancement share of each audit row, at the design P50, is the same
// number econ.EnhanceShare computes (CBT-B07; P0-B15 hand calculation;
// P0-D14 测试先行 4).
func TestGraduationEnhanceShareMatchesRules(t *testing.T) {
	in := gradInput(t, 500)
	targets, err := in.Targets()
	if err != nil {
		t.Fatal(err)
	}
	res, err := GraduationCycles(in, BaseGradScenario(), targets)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, r := range res {
		if r.AuditNode == 0 {
			continue
		}
		want, err := econ.EnhanceShare(in.Econ, in.Forge, r.Target.Band, r.AuditNode)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(r.ShareDesign-want.P50Share) > 1e-12 || r.ShareWithin != want.Within || r.Materials != want.Materials {
			t.Errorf("%s %s node %d: share %v within %v mats %d, rules %+v", r.Target.Band, r.Target.Realm, r.AuditNode, r.ShareDesign, r.ShareWithin, r.Materials, want)
		}
		checked++
	}
	if checked != 5 {
		t.Errorf("%d audit rows checked, want 5 (G1 nodes 1/8/20, G2 node 12, G3 node 20)", checked)
	}
}

// The report lists every band beside its target, the enhancement shares,
// and the two P0-G08 review conclusions.
func TestGraduationReport(t *testing.T) {
	in := gradInput(t, gradReportChars)
	rep, err := Graduation(in)
	if err != nil {
		t.Fatal(err)
	}
	md := rep.Markdown()
	for _, want := range []string{"档位周期", "强化有效时间占比", "来源占比", "卡槽", "资源流量", "G2 四件套", "G3 六件套", "团队首领每周次数"} {
		if !strings.Contains(md, want) {
			t.Errorf("report misses %q", want)
		}
	}
	items, err := GraduationReviews(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "g2-four-set" || items[1].ID != "g3-six-set" {
		t.Fatalf("review items %+v", items)
	}
	for _, it := range items {
		if it.Scope == "" || len(it.Inputs) == 0 || len(it.Results) == 0 || it.Recommendation == "" {
			t.Errorf("%s incomplete: %+v", it.ID, it)
		}
	}
}
