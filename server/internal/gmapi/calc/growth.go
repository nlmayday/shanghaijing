package calc

import (
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// Limits of CalcGrowthTime: the request runs inline.
const (
	growthMaxCharacters = 5_000
	growthMinDailyMs    = 360_000     // 0.1 h a day
	growthMaxDayWork    = 2_000_000   // virtual characters × days per request
	growthDesignMs      = 504_000_000 // 140 h, the order of magnitude of the full track
	msPerDay            = 24 * 3_600_000
	msPerMilliHour      = 3_600
)

// calcGrowthTime is shj-sim growth for one play pattern (06 §6, §7, §10,
// §12.1): node arrival days and effective hours, analytic (all percentiles
// equal) when virtual_characters is 0. manual_share_bps 0 is read as
// unspecified, i.e. all manual.
func calcGrowthTime(c *call, req *pb.CalcGrowthTimeRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Realm); err != nil {
		return nil, unbound(bind.Realm, err)
	}
	sc, err := growthScenario(req)
	if err != nil {
		return nil, err
	}
	n := req.GetVirtualCharacters()
	if n < 0 || n > growthMaxCharacters {
		return nil, invalid("virtual_characters must be 0–5000", "virtual_characters")
	}
	if max(n, 1)*(growthDesignMs/req.GetDailyEffectiveMs()) > growthMaxDayWork {
		return nil, invalid("virtual_characters × days too large for an inline request", "virtual_characters", "daily_effective_ms")
	}
	arr, err := sim.GrowthArrivals(sim.GrowthInput{Realm: env.Bundle.Realm.Params, Seed: c.seed, Characters: n}, sc)
	if err != nil {
		return nil, fromRules(err)
	}
	resp := &pb.CalcGrowthTimeResponse{}
	for _, a := range arr {
		resp.Nodes = append(resp.Nodes, &pb.NodeArrival{Node: int32(a.Node), CultivationRequired: a.Required,
			DesignCumulativeMs: a.DesignStdMH * msPerMilliHour,
			EffectiveMs:        &pb.Percentiles{P10: hoursMs(a.EffP10), P50: hoursMs(a.EffP50), P90: hoursMs(a.EffP90), P99: hoursMs(a.EffP99)},
			DaysMicro:          &pb.Percentiles{P10: daysMicro(a.P10), P50: daysMicro(a.P50), P90: daysMicro(a.P90), P99: daysMicro(a.P99)}})
	}
	return resp, nil
}

func growthScenario(req *pb.CalcGrowthTimeRequest) (sim.GrowthScenario, error) {
	daily := req.GetDailyEffectiveMs()
	if daily < growthMinDailyMs || daily > msPerDay {
		return sim.GrowthScenario{}, invalid("daily_effective_ms must be 0.1–24 h", "daily_effective_ms")
	}
	share := int64(req.GetManualShareBps())
	if share < 0 || share > num.BPSScale {
		return sim.GrowthScenario{}, invalid("manual_share_bps must be 0–10000", "manual_share_bps")
	}
	if share == 0 {
		share = num.BPSScale
	}
	if req.GetTargetNode() < 0 || req.GetServerMedianNode() < 0 {
		return sim.GrowthScenario{}, invalid("nodes must not be negative", "target_node", "server_median_node")
	}
	sc := sim.GrowthScenario{DailyMilliHours: daily / msPerMilliHour, Mode: sim.ModeManual,
		AutoShareBPS: num.BPSScale - share, TargetNode: build.Node(req.GetTargetNode())}
	switch {
	case req.GetOfflineMeditation() && req.GetMonthlyPass():
		sc.Mode = sim.ModeOfflinePass
	case req.GetOfflineMeditation():
		sc.Mode = sim.ModeOffline
	case req.GetServerMedianNode() > 0:
		sc.Mode, sc.MedianNode = sim.ModeCatchup, build.Node(req.GetServerMedianNode())
	}
	return sc, nil
}

func daysMicro(d float64) int64 { return int64(d) * microScale }
func hoursMs(h float64) int64   { return int64(h*3_600_000 + 0.5) }
