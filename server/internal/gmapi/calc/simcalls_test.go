package calc

import (
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P0-D15 成长时间: 1.5 standard hours a day pure online reaches node 20 at
// 06 §6's 140 cumulative hours in about 93 days (shj-sim growth, analytic
// when virtual_characters is 0).
func TestCalcGrowthTimeFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcGrowthTimeResponse
	mustOK(t)(doCall(t, s, "CalcGrowthTime", &pb.CalcGrowthTimeRequest{DailyEffectiveMs: 5_400_000, ManualShareBps: 10000}, &resp))
	nodes := resp.GetNodes()
	if len(nodes) != 19 {
		t.Fatalf("%d nodes", len(nodes))
	}
	last := nodes[len(nodes)-1]
	if last.GetNode() != 20 || last.GetDesignCumulativeMs() != 140*3_600_000 || last.GetCultivationRequired() != 704000 {
		t.Errorf("node 20 %+v", last)
	}
	d := last.GetDaysMicro()
	if d.GetP50() < 93_000_000 || d.GetP50() > 94_000_000 || d.GetP10() != d.GetP50() || d.GetP90() != d.GetP50() {
		t.Errorf("days %+v, want P50 93–94 days, all percentiles equal (analytic)", d)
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

// P0-D15 待核项: the repair-cap item (wild fan souls 5.6 × the cap in
// lianqi, not meeting 24 §5) and the fragment supply item.
func TestListReviewItemsFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.ListReviewItemsResponse
	mustOK(t)(doCall(t, s, "ListReviewItems", &pb.ListReviewItemsRequest{}, &resp))
	items := map[string]*pb.ReviewItem{}
	for _, it := range resp.GetItems() {
		items[it.GetItemId()] = it
	}
	// DEC-2026-088: the charged cost is capped, so the item meets 24 §5; the
	// list-price ratio stays as a result and the capped cost is added.
	rc := items["repair-cap"]
	if rc == nil || !rc.GetMeetsTarget() || rc.GetRecommendation() == "" || rc.GetScope() == "" {
		t.Fatalf("repair-cap item %+v", rc)
	}
	found := 0
	for _, v := range rc.GetResults() {
		if (v.GetKey() == "fan.HUANG.lianqi.ratio" && v.GetValueMicro() == 5_600_000) ||
			(v.GetKey() == "fan.HUANG.lianqi.capped_cost" && v.GetValueMicro() == 25*1_000_000) {
			found++
		}
	}
	if found != 2 {
		t.Errorf("repair-cap results %v", rc.GetResults())
	}
	// DEC-2026-090: judged on repair alone; a short combination pays the
	// missing fragments in spirit stone, so each combination lists its net
	// and its stone top-up, and the item names the rule.
	f := items["soul-fragments"]
	if f == nil || len(f.GetResults()) != 24 {
		t.Fatalf("soul-fragments item %+v", f)
	}
	if k0, k1 := f.GetResults()[0].GetKey(), f.GetResults()[1].GetKey(); k0 != "zhuji.HUANG.x0.5.net" || k1 != "zhuji.HUANG.x0.5.stone_topup" {
		t.Errorf("soul-fragments first keys %q %q", k0, k1)
	}
	if r := f.GetRecommendation(); !strings.Contains(r, "元婴、化神碎片供不应求，由灵石补足；洗练进度受碎片供给限制") {
		t.Errorf("soul-fragments recommendation lacks the design trade-off line: %q", r)
	}
	if r := f.GetRecommendation(); !strings.Contains(r, "DEC-2026-090") || !strings.Contains(r, "灵石") || strings.Contains(r, "裁决") {
		t.Errorf("soul-fragments recommendation %q", r)
	}
}
