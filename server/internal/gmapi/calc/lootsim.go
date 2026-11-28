package calc

import (
	"errors"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// Sampling limits of SimulateLoot: up to lootMaxSamples the request runs
// inline; above it, up to lootMaxJobSamples, it runs as a job (GetJob). The
// intervals are Bonferroni simultaneous 99% intervals over the response's
// checks, the shj-sim loot convention (DEC-2026-088, DEC-2026-090).
const (
	lootMaxSamples     = 200_000
	lootMaxJobSamples  = 1_000_000
	lootDefaultSamples = 10_000
	lootConfidenceBPS  = 9900
	lootProgressSteps  = 100
	genIDStride        = 64 // generation event IDs reserved per sampled death
)

// simulateLoot samples rules/loot.ResolveDeath for one monster rank and
// node, seeded from ctx.seed (each sample is death event seed+i), and
// compares the observed rates with the configured chances and grade pool
// (10 §8–§10; 07 §10.1 luck published with and without luck).
func (s *Server) simulateLoot(c *call, req *pb.SimulateLootRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Loot); err != nil {
		return nil, unbound(bind.Loot, err)
	}
	p := env.Bundle.Loot.Params
	ev, tp, err := lootEvent(p, req)
	if err != nil {
		return nil, err
	}
	n := req.GetSamples()
	if n == 0 {
		n = lootDefaultSamples
	}
	if n < 0 || n > lootMaxJobSamples {
		return nil, invalid("samples must be 1–1000000 (above 200000 as a job)", "samples")
	}
	dist, err := loot.GradePool(p, ev)
	if err != nil {
		return nil, fromRules(err, "monster_rank", "quality_pool_id")
	}
	run := lootRun{env: env, req: req, ev: ev, tp: tp, n: n, seed: c.seed, dist: dist}
	if n <= lootMaxSamples {
		return run.do(nil)
	}
	meta := c.meta()
	return s.startJob(c.jobKey("SimulateLoot", req), func(progress func(int32)) (proto.Message, error) {
		resp, err := run.do(progress)
		if err != nil {
			return nil, err
		}
		resp.Meta = meta
		return resp, nil
	}, &pb.SimulateLootResponse{}), nil
}

// lootRun is one validated SimulateLoot request.
type lootRun struct {
	env  *Env
	req  *pb.SimulateLootRequest
	ev   loot.DeathEvent
	tp   loot.TierProfile
	n    int64
	seed uint64
	dist loot.GradeDistribution
}

func (r lootRun) do(progress func(int32)) (*pb.SimulateLootResponse, error) {
	p := r.env.Bundle.Loot.Params
	tally, err := sampleDeaths(p, r.ev, r.tp, r.n, r.seed, r.dist, progress)
	if err != nil {
		return nil, err
	}
	resp := &pb.SimulateLootResponse{Samples: r.n, ConfidenceBps: lootConfidenceBPS, Estimates: tally.estimates(p, r.tp, r.dist)}
	if resp.Luck, err = luckComparison(p, r.ev, r.dist); err != nil {
		return nil, err
	}
	if r.req.GetCheckGenerationLegality() {
		resp.Legality = &pb.LegalityStats{EquipmentGenerated: tally.equipment, EquipmentIllegal: tally.illegal, SoulSamples: tally.souls}
	}
	if r.env.Bundle.Econ.Err == nil {
		resp.Hourly, err = lootHourly(p, r.ev, r.env.Bundle.Econ.Params.Trade.Baseline.KillsPerHour)
	}
	return resp, err
}

// lootEvent builds the death snapshot of the request; quality_pool_id picks
// the cave of the pool rule that names it.
func lootEvent(p loot.Params, req *pb.SimulateLootRequest) (loot.DeathEvent, loot.TierProfile, error) {
	i := slices.IndexFunc(p.Tiers, func(t loot.TierProfile) bool { return string(t.Tier) == req.GetMonsterRank() })
	if i < 0 {
		return loot.DeathEvent{}, loot.TierProfile{}, invalid("unknown monster rank "+req.GetMonsterRank(), "monster_rank")
	}
	ev := loot.DeathEvent{Tier: p.Tiers[i].Tier, Node: build.Node(req.GetNode()), Luck: int64(req.GetLuck()), AutoBattle: req.GetAutoBattle(), Eligible: 1}
	if len(p.Regions) > 0 {
		ev.Region = p.Regions[0].Region
	}
	if id := req.GetQualityPoolId(); id != "" {
		j := slices.IndexFunc(p.PoolSelect, func(r loot.PoolRule) bool { return r.Pool == id })
		if j < 0 {
			return loot.DeathEvent{}, loot.TierProfile{}, invalid("unknown quality pool "+id, "quality_pool_id")
		}
		ev.CaveTier = p.PoolSelect[j].CaveTier
	}
	return ev, p.Tiers[i], nil
}

type lootTally struct {
	equipRolls, equipHits, soulRolls, soulHits int64
	equipment, illegal, souls                  int64
	grades                                     []int64
}

func sampleDeaths(p loot.Params, ev loot.DeathEvent, tp loot.TierProfile, n int64, seed uint64, dist loot.GradeDistribution, progress func(int32)) (lootTally, error) {
	t := lootTally{grades: make([]int64, len(p.Grades))}
	every := max(n/lootProgressSteps, 1)
	for i := range n {
		if progress != nil && i%every == 0 {
			progress(share(int(i), int(n)))
		}
		ev.EventID = seed + uint64(i)
		ev.GenEventIDs = ev.GenEventIDs[:0]
		for k := range uint64(tp.EquipRolls + tp.SoulRolls) {
			ev.GenEventIDs = append(ev.GenEventIDs, ev.EventID*genIDStride+k)
		}
		r, err := loot.ResolveDeath(p, ev, contract.PlatformStreams{})
		if errors.Is(err, loot.ErrInvalidEvent) {
			return t, invalid(err.Error(), "monster_rank", "node")
		}
		if err != nil {
			return t, fromRules(err)
		}
		t.add(p, r, dist)
	}
	return t, nil
}

func (t *lootTally) add(p loot.Params, r loot.DeathResult, dist loot.GradeDistribution) {
	for _, roll := range r.Rolls {
		hit := len(roll.Path) > 0 && roll.Path[0].Result != ""
		switch roll.PoolID {
		case loot.PoolEquipment:
			t.equipRolls++
			if hit {
				t.equipHits++
			}
		case loot.PoolSoul:
			t.soulRolls++
			if hit {
				t.soulHits++
			}
		}
	}
	for _, e := range r.Equipment {
		t.equipment++
		gi := slices.Index(p.Grades, e.Grade)
		if gi < 0 || dist.Weights[gi] == 0 {
			t.illegal++
			continue
		}
		t.grades[gi]++
	}
	t.souls += int64(len(r.Souls))
}

// lootCheck is one binomial check before its interval is set.
type lootCheck struct {
	id           string
	trials, hits int64
	theory       float64
}

func (t lootTally) estimates(p loot.Params, tp loot.TierProfile, dist loot.GradeDistribution) []*pb.ProbabilityEstimate {
	checks := []lootCheck{
		{"equip.success", t.equipRolls, t.equipHits, tp.EquipChance.Float64()},
		{"soul.success", t.soulRolls, t.soulHits, tp.SoulChance.Float64()},
	}
	var sum uint64
	for _, w := range dist.Weights {
		sum += w
	}
	for i, g := range p.Grades {
		if sum > 0 {
			checks = append(checks, lootCheck{"equip.quality." + string(g), t.equipment - t.illegal, t.grades[i], float64(dist.Weights[i]) / float64(sum)})
		}
	}
	var m int64
	for _, c := range checks {
		if c.trials > 0 {
			m++
		}
	}
	z := sim.BonferroniZ(sim.FamilyAlpha, m)
	out := make([]*pb.ProbabilityEstimate, 0, len(checks))
	for _, c := range checks {
		out = append(out, estimate(c, z))
	}
	return out
}

// estimate is a binomial rate with its interval around the theoretical
// value: sim.BinomialCIZ at the Bonferroni z of the response's checks.
func estimate(c lootCheck, z float64) *pb.ProbabilityEstimate {
	e := &pb.ProbabilityEstimate{MetricId: c.id, Trials: c.trials, Hits: c.hits, TheoreticalMicro: toMicro(c.theory)}
	if c.trials == 0 {
		e.WithinCi = true
		return e
	}
	ci := sim.BinomialCIZ(c.trials, c.hits, c.theory, z)
	e.ObservedMicro, e.CiLowMicro, e.CiHighMicro = toMicro(ci.Observed), toMicro(ci.Low), toMicro(ci.High)
	e.WithinCi = ci.Within
	return e
}

func luckComparison(p loot.Params, ev loot.DeathEvent, with loot.GradeDistribution) ([]*pb.LuckComparison, error) {
	ev.Luck = 0
	without, err := loot.GradePool(p, ev)
	if err != nil {
		return nil, fromRules(err)
	}
	share := func(w []uint64, i int) int64 {
		var sum uint64
		for _, x := range w {
			sum += x
		}
		if sum == 0 {
			return 0
		}
		v, _ := num.MulDiv(int64(w[i]), microScale, int64(sum), num.HalfUp)
		return v
	}
	out := make([]*pb.LuckComparison, 0, len(p.Grades))
	for i, g := range p.Grades {
		out = append(out, &pb.LuckComparison{QualityId: string(g), WithoutLuckMicro: share(without.Weights, i), WithLuckMicro: share(with.Weights, i)})
	}
	return out, nil
}

// lootHourly is the analytic equipment yield of an effective hour of
// identical kills (00 §4; 23 §7.1) from loot.ExpectedEquipment.
func lootHourly(p loot.Params, ev loot.DeathEvent, killsPerHour int64) ([]*pb.HourlyExpectation, error) {
	if killsPerHour <= 0 {
		return nil, nil
	}
	x, err := loot.ExpectedEquipment(p, ev, killsPerHour)
	if err != nil {
		return nil, fromRules(err)
	}
	out := []*pb.HourlyExpectation{{MetricId: "equip.total", PerHourMicro: toMicro(x.Total)}, {MetricId: "equip.class_weapon", PerHourMicro: toMicro(x.PerClassWeapon)}}
	for _, s := range p.Slots {
		out = append(out, &pb.HourlyExpectation{MetricId: "equip.slot." + string(s.Slot), PerHourMicro: toMicro(x.PerSlot[s.Slot])})
	}
	return out, nil
}
