package calc

import (
	"fmt"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// P0-D15 成长时间: 1.5 standard hours a day pure online, analytic when
// virtual_characters is 0 (all percentiles equal). P1-D21: node 20's
// cultivation, design hours and arrival day are computed with shj-sim
// growth from the current configuration, not pinned.
func TestCalcGrowthTimeFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcGrowthTimeResponse
	req := &pb.CalcGrowthTimeRequest{DailyEffectiveMs: 5_400_000, ManualShareBps: 10000}
	mustOK(t)(doCall(t, s, "CalcGrowthTime", req, &resp))
	nodes := resp.GetNodes()
	if len(nodes) != 19 {
		t.Fatalf("%d nodes", len(nodes))
	}
	last := nodes[len(nodes)-1]
	want := growthNodeFromConfig(t, req, 20)
	if last.GetNode() != 20 || last.GetDesignCumulativeMs() != want.DesignStdMH*msPerMilliHour || last.GetCultivationRequired() != want.Required {
		t.Errorf("node 20 %+v, want cultivation %d, design %d milli-hours (current configuration)", last, want.Required, want.DesignStdMH)
	}
	d := last.GetDaysMicro()
	if d.GetP50() != daysMicro(want.P50) || d.GetP10() != d.GetP50() || d.GetP90() != d.GetP50() {
		t.Errorf("days %+v, want P50 %d micro days from the current configuration, all percentiles equal (analytic)", d, daysMicro(want.P50))
	}
	var sim pb.CalcGrowthTimeResponse
	mustOK(t)(doCall(t, s, "CalcGrowthTime", &pb.CalcGrowthTimeRequest{DailyEffectiveMs: 5_400_000, ManualShareBps: 10000, OfflineMeditation: true, VirtualCharacters: 100, TargetNode: 9}, &sim))
	if n := sim.GetNodes(); len(n) != 8 || n[7].GetNode() != 9 || n[7].GetDaysMicro().GetP10() > n[7].GetDaysMicro().GetP90() {
		t.Errorf("target node 9: %+v", n)
	}
	if code, _ := doCall(t, s, "CalcGrowthTime", &pb.CalcGrowthTimeRequest{DailyEffectiveMs: 0}, &pb.CalcGrowthTimeResponse{}); code != 400 {
		t.Errorf("zero hours: status %d, want 400", code)
	}
}

// growthNodeFromConfig is shj-sim growth's arrival at node on the formal
// configuration for the request's play pattern.
func growthNodeFromConfig(t *testing.T, req *pb.CalcGrowthTimeRequest, node build.Node) sim.NodeArrival {
	t.Helper()
	env, err := formalEnvs.Base()
	if err != nil {
		t.Fatal(err)
	}
	sc, err := growthScenario(req)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := sim.GrowthArrivals(sim.GrowthInput{Realm: env.Bundle.Realm.Params}, sc)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range arr {
		if a.Node == node {
			return a
		}
	}
	t.Fatalf("shj-sim growth has no node %d", node)
	return sim.NodeArrival{}
}

// P0-D15 待核项: the repair-cap item and the fragment supply item. P1-D21:
// the repair ratios, capped costs and whether the items meet their targets
// are computed with shj-sim repair-cap and loot from the current
// configuration, not pinned.
func TestListReviewItemsFormal(t *testing.T) {
	resp := formalReviewItems(t)
	items := map[string]*pb.ReviewItem{}
	for _, it := range resp.GetItems() {
		items[it.GetItemId()] = it
	}
	env, err := formalEnvs.Base()
	if err != nil {
		t.Fatal(err)
	}
	assertRepairCapFromConfig(t, env, items["repair-cap"])
	assertFragmentsFromConfig(t, env, items["soul-fragments"])
}

// assertRepairCapFromConfig: DEC-2026-088 caps the charged cost; the item
// meets 24 §5 when no capped cost is over its cap, and lists every cell's
// list-price ratio and capped cost as shj-sim repair-cap computes them.
func assertRepairCapFromConfig(t *testing.T, env *Env, rc *pb.ReviewItem) {
	t.Helper()
	if rc == nil || rc.GetRecommendation() == "" || rc.GetScope() == "" {
		t.Fatalf("repair-cap item %+v", rc)
	}
	in, err := sim.NewRepairCapInput(env.Bundle, env.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := sim.RepairCapRows(in, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, meets := reviewValues(rc.GetResults()), true
	for _, r := range rows {
		key := fmt.Sprintf("%s.%s.%s.", r.Grade, r.RiskTier, r.Realm)
		if g, ok := got[key+"ratio"]; !ok || g != r.RatioBPS*microPerBPS {
			t.Errorf("%sratio %d, want %d (current configuration)", key, g, r.RatioBPS*microPerBPS)
		}
		if g, ok := got[key+"capped_cost"]; !ok || g != r.CappedCost*microScale {
			t.Errorf("%scapped_cost %d, want %d (current configuration)", key, g, r.CappedCost*microScale)
		}
		meets = meets && !r.CappedOver
	}
	if len(rows) == 0 || len(rc.GetResults()) != 2*len(rows) || rc.GetMeetsTarget() != meets {
		t.Errorf("repair-cap: %d results for %d cells, meets %v, want %v", len(rc.GetResults()), len(rows), rc.GetMeetsTarget(), meets)
	}
}

// assertFragmentsFromConfig: DEC-2026-090 judges repair alone; a short
// combination pays the missing fragments in spirit stone, so each
// combination lists its net and its stone top-up, and the design trade-off
// line appears exactly when some combination is short.
func assertFragmentsFromConfig(t *testing.T, env *Env, f *pb.ReviewItem) {
	t.Helper()
	in, err := sim.NewFragmentInput(env.Bundle, env.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	combos, err := sim.FragmentCombos(in)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil || len(combos) == 0 || len(f.GetResults()) != 2*len(combos) || !f.GetMeetsTarget() {
		t.Fatalf("soul-fragments item %+v for %d combinations", f, len(combos))
	}
	short := false
	for i, c := range combos {
		key := fmt.Sprintf("%s.%s.x%s.", c.Realm, c.CaveTier, trimFloat(c.Scale))
		if k0, k1 := f.GetResults()[2*i].GetKey(), f.GetResults()[2*i+1].GetKey(); k0 != key+"net" || k1 != key+"stone_topup" {
			t.Errorf("soul-fragments keys %q %q, want %snet, %sstone_topup", k0, k1, key, key)
		}
		short = short || !c.Balanced()
	}
	r := f.GetRecommendation()
	if strings.Contains(r, "元婴、化神碎片供不应求，由灵石补足；洗练进度受碎片供给限制") != short {
		t.Errorf("soul-fragments recommendation (short combinations: %v) design trade-off line: %q", short, r)
	}
	if !strings.Contains(r, "DEC-2026-090") || (short && !strings.Contains(r, "灵石")) || strings.Contains(r, "裁决") {
		t.Errorf("soul-fragments recommendation %q", r)
	}
}
