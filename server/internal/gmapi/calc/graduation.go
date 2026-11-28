package calc

import (
	"fmt"
	"math"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// Limits of CalcGraduationCycle (a job). A band not reached by the
// simulation cap reports -1 in effective_ms.
const (
	gradMaxCharacters = 1_000_000
	msPerHour         = 3_600_000
	notReachedMs      = -1
)

// graduationInput binds shj-sim graduation to an Env.
func graduationInput(env *Env, seed uint64, chars int64) (sim.GraduationInput, error) {
	for _, p := range []bind.Package{bind.Loot, bind.Econ, bind.Forge, bind.Realm} {
		if err := env.Bundle.Err(p); err != nil {
			return sim.GraduationInput{}, unbound(p, err)
		}
	}
	if env.Snapshot == nil {
		return sim.GraduationInput{}, notImplemented("毕业周期需要已加载的配置快照")
	}
	in, err := sim.NewGraduationInput(env.Bundle, env.Snapshot)
	if err != nil {
		return in, fromRules(err)
	}
	in.Seed, in.Characters = seed, chars
	return in, nil
}

// calcGraduationCycle is shj-sim graduation for one scenario (23 §7, §10;
// 00 §5, §9 item 4) as a job: G1 for every realm in realm order, then G2
// and G3. trade_participation_bps is taken as given (0 = no market);
// manual_share_bps 0 is read as unspecified, i.e. all manual.
func (s *Server) calcGraduationCycle(c *call, req *pb.CalcGraduationCycleRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	sc, err := gradScenario(req)
	if err != nil {
		return nil, err
	}
	n := req.GetVirtualCharacters()
	if n < 0 || n > gradMaxCharacters {
		return nil, invalid("virtual_characters must be 0–1000000", "virtual_characters")
	}
	in, err := graduationInput(env, c.seed, n)
	if err != nil {
		return nil, err
	}
	targets, err := gradTargets(in, req.GetBands())
	if err != nil {
		return nil, err
	}
	meta := c.meta()
	info := s.jobs.start(c.jobKey("CalcGraduationCycle", req), func(progress func(int32)) (proto.Message, error) {
		resp := &pb.CalcGraduationCycleResponse{Meta: meta}
		for i, tg := range targets {
			res, err := sim.GraduationCycles(in, sc, []sim.GradTarget{tg})
			if err != nil {
				return nil, err
			}
			bc, err := bandCycle(in, res[0])
			if err != nil {
				return nil, err
			}
			resp.Bands = append(resp.Bands, bc)
			progress(int32((i + 1) * num.BPSScale / len(targets)))
		}
		return resp, nil
	})
	return &pb.CalcGraduationCycleResponse{Job: info}, nil
}

// jobKey identifies a job: method, snapshot, resolved seed and request.
func (c *call) jobKey(method string, req proto.Message) string {
	b, _ := proto.MarshalOptions{Deterministic: true}.Marshal(req)
	return fmt.Sprintf("%s|%s|%d|%x", method, c.configHash(), c.seed, b)
}

func gradScenario(req *pb.CalcGraduationCycleRequest) (sim.GradScenario, error) {
	sc := sim.BaseGradScenario()
	sc.Name = "request"
	if d := req.GetDailyEffectiveMs(); d != 0 {
		if d < growthMinDailyMs || d > msPerDay {
			return sc, invalid("daily_effective_ms must be 0.1–24 h", "daily_effective_ms")
		}
		sc.DailyMilliHours = d / msPerMilliHour
	}
	t := int64(req.GetTradeParticipationBps())
	m := int64(req.GetManualShareBps())
	if t < 0 || t > num.BPSScale || m < 0 || m > num.BPSScale {
		return sc, invalid("trade_participation_bps and manual_share_bps must be 0–10000", "trade_participation_bps", "manual_share_bps")
	}
	sc.TradeBPS = t
	if m > 0 {
		sc.AutoShareBPS = num.BPSScale - m
	}
	switch req.GetPartyMode() {
	case pb.PartyMode_PARTY_MODE_SOLO:
		sc.Party = sim.PartySolo
	case pb.PartyMode_PARTY_MODE_SECT:
		sc.Party = sim.PartySect
	case pb.PartyMode_PARTY_MODE_UNSPECIFIED, pb.PartyMode_PARTY_MODE_FIXED_PARTY:
		sc.Party = sim.PartyFixed
	default:
		return sc, invalid("unknown party_mode", "party_mode")
	}
	return sc, nil
}

var bandEnum = map[build.Band]pb.BuildBand{build.BandG1: pb.BuildBand_BUILD_BAND_G1, build.BandG2: pb.BuildBand_BUILD_BAND_G2, build.BandG3: pb.BuildBand_BUILD_BAND_G3}

// gradTargets keeps the requested bands of sim's target list (all when
// empty); G0 is not simulated.
func gradTargets(in sim.GraduationInput, bands []pb.BuildBand) ([]sim.GradTarget, error) {
	all, err := in.Targets()
	if err != nil {
		return nil, fromRules(err)
	}
	if len(bands) == 0 {
		return all, nil
	}
	want := map[pb.BuildBand]bool{}
	for _, b := range bands {
		if b != pb.BuildBand_BUILD_BAND_G1 && b != pb.BuildBand_BUILD_BAND_G2 && b != pb.BuildBand_BUILD_BAND_G3 {
			return nil, invalid("bands must be G1, G2 or G3", "bands")
		}
		want[b] = true
	}
	var out []sim.GradTarget
	for _, t := range all {
		if want[bandEnum[t.Band]] {
			out = append(out, t)
		}
	}
	return out, nil
}

func hoursToMs(h float64) int64 {
	if math.IsInf(h, 1) {
		return notReachedMs
	}
	return int64(h*msPerHour + 0.5)
}

func ratioBPS(v float64) int32 { return int32(math.Round(v * num.BPSScale)) }

func verdictEnum(v sim.Verdict) pb.Verdict {
	switch v {
	case sim.VerdictPass:
		return pb.Verdict_VERDICT_PASS
	case sim.VerdictP90Over:
		return pb.Verdict_VERDICT_OUTSIDE_OBSERVE
	}
	return pb.Verdict_VERDICT_BLOCKING
}

func bandCycle(in sim.GraduationInput, c sim.CycleResult) (*pb.BandCycle, error) {
	bc := &pb.BandCycle{Band: bandEnum[c.Target.Band], RealmId: string(c.Target.Realm),
		EffectiveMs: &pb.Percentiles{P10: hoursToMs(c.Hours.P10), P50: hoursToMs(c.Hours.P50), P90: hoursToMs(c.Hours.P90), P99: hoursToMs(c.Hours.P99)},
		TargetP50Ms: hoursToMs(c.TargetP50), TargetP90Ms: hoursToMs(c.TargetP90), Verdict: verdictEnum(sim.VerdictOf(c)),
		EnhancementShareBps: ratioBPS(c.ShareDesign), EnhancementShareMinBps: ratioBPS(c.ShareMin), EnhancementShareMaxBps: ratioBPS(c.ShareMax)}
	for _, k := range sim.SourceOrder() {
		if v, ok := c.Sources[k]; ok {
			bc.Sources = append(bc.Sources, &pb.SourceShare{SourceKind: k, ShareBps: ratioBPS(v)})
		}
	}
	top := 0.0
	for _, s := range c.Slots {
		top = math.Max(top, s.LastShare)
	}
	for _, s := range c.Slots {
		sc := &pb.SlotCompletion{SlotId: string(s.Slot), P50Ms: hoursToMs(s.P50)}
		if s.LastShare == top && top > 0 {
			sc.Bottleneck = "LAST_ITEM"
		}
		bc.Slots = append(bc.Slots, sc)
	}
	if c.MaterialBound > 0 {
		bc.Slots = append(bc.Slots, &pb.SlotCompletion{SlotId: "MATERIAL", P50Ms: hoursToMs(c.EnhanceHours), Bottleneck: "ENHANCEMENT"})
	}
	flows, err := sim.Flows(in, c)
	if err != nil {
		return nil, fromRules(err)
	}
	for _, f := range flows {
		bc.Flows = append(bc.Flows, &pb.ResourceFlow{ResourceId: f.Resource, MintedAmount: int64(math.Round(f.Minted)), ConsumedAmount: int64(math.Round(f.Consumed)), NetAmount: int64(math.Round(f.Net))})
		if f.MarketPay > 0 {
			bc.Flows = append(bc.Flows, &pb.ResourceFlow{ResourceId: f.Resource + ".market_purchase", ConsumedAmount: int64(math.Round(f.MarketPay))})
		}
	}
	return bc, nil
}
