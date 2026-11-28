package calc

import (
	"math"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// recomputeWithOverrides runs shj-sim graduation and economy on the base
// snapshot and on the overlay with the same seed and lists every metric's
// before and after (BG-10). Reward-ledger and loot differences are not
// part of P0-D14.
func (s *Server) recomputeWithOverrides(c *call, req *pb.RecomputeWithOverridesRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if len(c.overrides) == 0 {
		return nil, invalid("ctx.overrides must not be empty", "ctx.overrides")
	}
	reports := req.GetReports()
	if len(reports) == 0 {
		reports = []pb.ImpactReport{pb.ImpactReport_IMPACT_REPORT_GRADUATION, pb.ImpactReport_IMPACT_REPORT_ECONOMY}
	}
	for _, r := range reports {
		if r != pb.ImpactReport_IMPACT_REPORT_GRADUATION && r != pb.ImpactReport_IMPACT_REPORT_ECONOMY {
			return nil, notImplemented("覆盖差异目前只含毕业周期与经济骨架（P0-D14）；奖励总账与掉落差异未接入")
		}
	}
	base, alt := c.base, env
	if _, err := graduationInput(base, c.seed, 0); err != nil {
		return nil, err
	}
	if _, err := graduationInput(alt, c.seed, 0); err != nil {
		return nil, err
	}
	meta := c.meta()
	seed := c.seed
	info := s.jobs.start(c.jobKey("RecomputeWithOverrides", req), func(progress func(int32)) (proto.Message, error) {
		resp := &pb.RecomputeWithOverridesResponse{Meta: meta}
		if slices.Contains(reports, pb.ImpactReport_IMPACT_REPORT_GRADUATION) {
			d, err := graduationDiffs(base, alt, seed)
			if err != nil {
				return nil, err
			}
			resp.Diffs = append(resp.Diffs, d...)
		}
		progress(num.BPSScale / 2)
		if slices.Contains(reports, pb.ImpactReport_IMPACT_REPORT_ECONOMY) {
			d, err := economyDiffs(base, alt, seed)
			if err != nil {
				return nil, err
			}
			resp.Diffs = append(resp.Diffs, d...)
		}
		return resp, nil
	})
	return &pb.RecomputeWithOverridesResponse{Job: info}, nil
}

func graduationDiffs(base, alt *Env, seed uint64) ([]*pb.MetricDiff, error) {
	bin, err := graduationInput(base, seed, 0)
	if err != nil {
		return nil, err
	}
	ain, err := graduationInput(alt, seed, 0)
	if err != nil {
		return nil, err
	}
	rows, err := sim.GraduationDiff(bin, ain, sim.BaseGradScenario())
	if err != nil {
		return nil, fromRules(err)
	}
	out := make([]*pb.MetricDiff, 0, len(rows))
	for _, r := range rows {
		out = append(out, metricDiff(pb.ImpactReport_IMPACT_REPORT_GRADUATION, r.Metric, r.Unit, r.Before, r.After))
	}
	return out, nil
}

func economyInput(env *Env, seed uint64) (sim.EconomyInput, error) {
	for _, p := range []bind.Package{bind.Loot, bind.Econ, bind.Forge} {
		if err := env.Bundle.Err(p); err != nil {
			return sim.EconomyInput{}, unbound(p, err)
		}
	}
	in, err := sim.NewEconomyInput(env.Bundle, env.Snapshot)
	if err != nil {
		return in, fromRules(err)
	}
	in.Seed = seed
	return in, nil
}

// economyTotals are the summary metrics of a 365-day run.
func economyTotals(env *Env, seed uint64) (map[string]float64, error) {
	in, err := economyInput(env, seed)
	if err != nil {
		return nil, err
	}
	days, err := sim.EconomyRun(in)
	if err != nil {
		return nil, fromRules(err)
	}
	t := map[string]float64{}
	for _, d := range days {
		t["stone_minted"] += float64(d.Stone.Mint)
		t["stone_consumed"] += float64(d.Stone.Consume)
		t["stone_tax"] += float64(d.Stone.Tax)
		t["trades"] += float64(d.Trades)
		t["equipment_dropped"] += float64(d.Equipment.Drops)
		t["material_dropped"] += float64(d.Material.Drops)
	}
	last := days[len(days)-1]
	t["stone_stock_end"], t["material_stock_end"] = float64(last.Stone.Close), float64(last.Material.Close)
	if t["stone_minted"] > 0 {
		t["recovery_rate"] = (t["stone_consumed"] + t["stone_tax"]) / t["stone_minted"]
	}
	return t, nil
}

var economyMetrics = []struct{ id, unit string }{
	{"stone_minted", "spirit_stone"}, {"stone_consumed", "spirit_stone"}, {"stone_tax", "spirit_stone"}, {"recovery_rate", "ratio"},
	{"trades", "count"}, {"equipment_dropped", "count"}, {"material_dropped", "count"}, {"stone_stock_end", "spirit_stone"}, {"material_stock_end", "count"},
}

func economyDiffs(base, alt *Env, seed uint64) ([]*pb.MetricDiff, error) {
	b, err := economyTotals(base, seed)
	if err != nil {
		return nil, err
	}
	a, err := economyTotals(alt, seed)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.MetricDiff, 0, len(economyMetrics))
	for _, m := range economyMetrics {
		out = append(out, metricDiff(pb.ImpactReport_IMPACT_REPORT_ECONOMY, "economy."+m.id, m.unit, b[m.id], a[m.id]))
	}
	return out, nil
}

// metricDiff renders one difference; a band not reached by the cap reads
// -1 (micro -1000000) and has no relative change.
func metricDiff(r pb.ImpactReport, id, unit string, before, after float64) *pb.MetricDiff {
	fin := func(v float64) float64 {
		if math.IsInf(v, 0) {
			return -1
		}
		return v
	}
	b, a := fin(before), fin(after)
	d := &pb.MetricDiff{Report: r, MetricId: id, Unit: unit, BaselineMicro: microOf(b), OverrideMicro: microOf(a), DeltaMicro: microOf(a) - microOf(b)}
	if b > 0 && a >= 0 {
		d.DeltaBps = int32(math.Round((a - b) / b * num.BPSScale))
	}
	return d
}

func microOf(v float64) int64 { return int64(math.Round(v * microScale)) }
