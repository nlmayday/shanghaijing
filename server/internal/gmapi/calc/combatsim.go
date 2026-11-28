package calc

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// Run counts of the simulation interfaces (P0-D11: at least 200 seeds per
// matrix cell; the rotation of shj-sim rotation).
const (
	defaultMatrixSeeds  = 200
	rotationSeeds       = 10
	maxMatchSimulations = 20000
)

// combatEnvs caches the combat simulation input of the base Env (overlays
// are request-local and bound per request).
type combatEnvs struct {
	mu   sync.Mutex
	env  *Env
	sim  *sim.CombatEnv
	fail error
}

// combatEnv binds the shj-sim combat input for env.
func (c *call) combatEnv(env *Env) (*sim.CombatEnv, error) {
	if env.Snapshot == nil {
		return nil, notImplemented("战斗仿真要读配置快照：当前环境没有快照")
	}
	cache := &c.srv.combat
	if env == c.base {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		if cache.env == env {
			return cache.sim, cache.fail
		}
	}
	ce, err := sim.NewCombatEnv(env.Snapshot, env.Bundle)
	var out error
	if err != nil {
		out = notImplemented("战斗仿真绑定失败：" + err.Error())
	}
	if env == c.base {
		cache.env, cache.sim, cache.fail = env, ce, out
	}
	return ce, out
}

var bandIDs = map[pb.BuildBand]build.Band{pb.BuildBand_BUILD_BAND_G0: "G0", pb.BuildBand_BUILD_BAND_G1: "G1", pb.BuildBand_BUILD_BAND_G2: "G2", pb.BuildBand_BUILD_BAND_G3: "G3"}

var bandEnds = map[pb.AttributeBandEnd]matrix.BandEnd{pb.AttributeBandEnd_ATTRIBUTE_BAND_END_ATTACK: "ATTACK",
	pb.AttributeBandEnd_ATTRIBUTE_BAND_END_MIDDLE: "MID", pb.AttributeBandEnd_ATTRIBUTE_BAND_END_DEFENSE: "DEFENSE"}

var verdicts = map[matrix.Verdict]pb.Verdict{matrix.VerdictPass: pb.Verdict_VERDICT_PASS, matrix.VerdictObserve: pb.Verdict_VERDICT_OUTSIDE_OBSERVE,
	matrix.VerdictBlock: pb.Verdict_VERDICT_BLOCKING}

// calcMatchDuration runs one ordered duel through shj-sim's duel library
// (04 §3.1, DEC-2026-012): the static estimator has no configured inputs
// (ISS-102), so simulations must be positive.
func calcMatchDuration(c *call, req *pb.CalcMatchDurationRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	band, ok := bandIDs[req.GetBand()]
	end, okEnd := bandEnds[req.GetBandEnd()]
	n := req.GetSimulations()
	switch {
	case !ok:
		return nil, invalid("band required", "band")
	case !okEnd:
		return nil, invalid("band_end required", "band_end")
	case n <= 0:
		return nil, invalid("simulations must be positive: the 04 §3.1 static estimator inputs are not configured (ISS-102)", "simulations")
	case n > maxMatchSimulations:
		return nil, invalid(fmt.Sprintf("simulations above %d", maxMatchSimulations), "simulations")
	case req.GetOpening() == pb.OpeningDistance_OPENING_DISTANCE_RANGED:
		return nil, notImplemented("远距离开局的距离没有出处（ISS-118），且时间轴内核不模拟移动")
	}
	ce, err := c.combatEnv(env)
	if err != nil {
		return nil, err
	}
	a, b := build.ManualID(req.GetAttackerManualId()), build.ManualID(req.GetDefenderManualId())
	for field, m := range map[string]build.ManualID{"attacker_manual_id": a, "defender_manual_id": b} {
		if _, ok := ce.Kit.Manuals[m]; !ok {
			return nil, invalid("unknown manual "+string(m), field)
		}
	}
	if !slices.Contains(ce.Matrix.Duels.Bands, band) {
		return nil, invalid(fmt.Sprintf("band %s is not a duel band %v", band, ce.Matrix.Duels.Bands), "band")
	}
	d := matrix.Duel{A: a, B: b, Band: band, End: end, Class: matrix.Classify(ce.Matrix, a, b), TimeLimit: ce.Matrix.Duels.Limit}
	x, err := sim.DuelOne(ce, d, sim.CombatOptions{Seed: c.seed, Seeds: int(n)})
	if err != nil {
		return nil, internalErr(err.Error())
	}
	line, bracket := ce.Matrix.Short, pb.DurationBracket_DURATION_BRACKET_SHORT
	if d.Class == matrix.DuelLong {
		line, bracket = ce.Matrix.Long, pb.DurationBracket_DURATION_BRACKET_LONG
	}
	resp := &pb.CalcMatchDurationResponse{
		SimTtkMs:         &pb.Percentiles{P10: int64(x.P10), P50: int64(x.Judgement.P50), P90: int64(x.Judgement.P90), P99: int64(x.P99)},
		AttackerWinBps:   share(x.AWins, x.Runs),
		FirstMoverWinBps: share(x.FirstWins, x.Runs),
		Bracket:          bracket,
		Thresholds: &pb.DurationThresholds{ObserveMinMs: int64(line.ObserveMin), ObserveMaxMs: int64(line.ObserveMax),
			BlockMinMs: int64(line.BlockMin), BlockMaxMs: int64(line.BlockMax)},
		Verdict:   verdicts[x.Judgement.Verdict],
		ReplayIds: x.TimeoutReplays,
		// matrix.EstimateDuel needs the 04 §3.1 per-cell inputs (mitigation,
		// shield PVP values); configuration carries none of them (ISS-102).
		StaticEstimateUnavailable: true,
	}
	if len(resp.ReplayIds) == 0 {
		resp.ReplayIds = []string{x.Replay}
	}
	return resp, nil
}

// share is k of n in basis points (half up).
func share(k, n int) int32 {
	if n <= 0 {
		return 0
	}
	v, _ := num.MulDiv(int64(k), num.BPSScale, int64(n), num.HalfUp)
	return int32(v)
}

// queryCombatMatrix starts (or finds) the 128-cell run of shj-sim matrix as a
// job keyed by config hash, seed and overrides; with run_id it returns that
// run's cells, filtered.
func (s *Server) queryCombatMatrix(c *call, req *pb.QueryCombatMatrixRequest) (proto.Message, error) {
	id := req.GetRunId()
	cacheHit := false
	if id == "" {
		env, err := c.ready()
		if err != nil {
			return nil, err
		}
		ce, err := c.combatEnv(env)
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("QueryCombatMatrix|%s|%d|%d|%s", c.configHash(), c.seed, s.matrixSeeds, overrideKey(c.overrides))
		id = jobID(key)
		meta, seeds, seed := c.meta(), s.matrixSeeds, c.seed
		cacheHit = s.jobs.start(key, func(progress func(int32)) (proto.Message, error) {
			cells, err := sim.MatrixCells(ce, sim.CombatOptions{Seed: seed, Seeds: seeds,
				Progress: func(done, total int) { progress(share(done, total)) }})
			if err != nil {
				return nil, err
			}
			out := &pb.QueryCombatMatrixResponse{Meta: meta, RunId: id, TotalCells: int32(len(cells)), ReportUrl: reportURL(id)}
			for _, cell := range cells {
				out.Cells = append(out.Cells, matrixCell(cell))
			}
			return out, nil
		}).GetCacheHit()
	}
	info, result, ok := s.jobs.get(id)
	if !ok {
		return nil, invalid("unknown or expired run", "run_id")
	}
	info.CacheHit = cacheHit
	full, done := result.(*pb.QueryCombatMatrixResponse)
	if !done {
		return &pb.QueryCombatMatrixResponse{Job: info, RunId: id}, nil
	}
	out := &pb.QueryCombatMatrixResponse{Job: info, RunId: id, TotalCells: full.GetTotalCells(), ReportUrl: full.GetReportUrl()}
	for _, cell := range full.GetCells() {
		if keepCell(cell, req) {
			out.Cells = append(out.Cells, cell)
		}
	}
	return out, nil
}

func overrideKey(ovs []*pb.ParamOverride) string {
	parts := make([]string, 0, len(ovs))
	for _, o := range ovs {
		parts = append(parts, o.GetKey()+"="+o.GetValue())
	}
	slices.Sort(parts)
	return strings.Join(parts, ";")
}

func keepCell(c *pb.MatrixCell, req *pb.QueryCombatMatrixRequest) bool {
	switch {
	case len(req.GetManualIds()) > 0 && !slices.Contains(req.GetManualIds(), c.GetManualId()):
	case len(req.GetBands()) > 0 && !slices.Contains(req.GetBands(), c.GetBand()):
	case len(req.GetModes()) > 0 && !slices.Contains(req.GetModes(), c.GetMode()):
	case len(req.GetTargetModes()) > 0 && !slices.Contains(req.GetTargetModes(), c.GetTargetMode()):
	case req.GetFlaggedOnly() && c.GetVerdict() == pb.Verdict_VERDICT_PASS:
	default:
		return true
	}
	return false
}

// matrixCell maps one cell summary; a cell with failing runs is outside the
// observation line and names its reasons (TIMEOUT, ATTACKER_DIED).
func matrixCell(c sim.CellSummary) *pb.MatrixCell {
	out := &pb.MatrixCell{CellId: c.Cell.ID, ClassId: string(c.Cell.Class), ManualId: string(c.Cell.Manual), Instances: 1, SeedsPerInstance: int64(c.Runs),
		Mode: pb.MatrixMode_MATRIX_MODE_PVP, TargetMode: pb.TargetMode_TARGET_MODE_GROUP, Verdict: pb.Verdict_VERDICT_PASS, ReplayIds: c.FailedReplays}
	for k, v := range bandIDs {
		if v == c.Cell.Band {
			out.Band = k
		}
	}
	if c.Cell.Scene == combat.ScenePVE {
		out.Mode = pb.MatrixMode_MATRIX_MODE_PVE
	}
	if c.Cell.TargetCount <= 1 {
		out.TargetMode = pb.TargetMode_TARGET_MODE_SINGLE
	}
	var reasons []string
	if c.Timeouts > 0 {
		reasons = append(reasons, "TIMEOUT")
	}
	if c.Deaths > 0 {
		reasons = append(reasons, "ATTACKER_DIED")
	}
	if len(reasons) > 0 {
		out.Verdict, out.FailureReason = pb.Verdict_VERDICT_OUTSIDE_OBSERVE, strings.Join(reasons, ",")
	}
	if len(out.ReplayIds) == 0 {
		out.ReplayIds = []string{c.Replay}
	}
	out.Metrics = &pb.CellMetrics{DpsMicro: toMicro(c.DPS), Burst_3S: c.Burst3, Ehp: c.EHP, Recovery_5S: c.Recovery5, Control_60SMs: c.Control60,
		Mobility_60SMm: c.Mobility60, TtkMs: &pb.Percentiles{P10: int64(c.TTK[0]), P50: int64(c.TTK[1]), P90: int64(c.TTK[2]), P99: int64(c.TTK[3])},
		ResourceCurve: remainingCurve(c)}
	return out
}

// remainingCurve approximates the remaining mana at the end of each 10 s
// segment from the mean spend per segment and the regeneration, capped at
// the pool per segment (the kernel caps every step).
func remainingCurve(c sim.CellSummary) []*pb.ResourcePoint {
	if c.MPMax <= 0 {
		return nil
	}
	mp := float64(c.MPMax)
	seg := float64(sim.ResourceBucket) / num.MillisPerSecond
	out := make([]*pb.ResourcePoint, 0, len(c.Curve))
	for i, spent := range c.Curve {
		mp = min(max(mp-float64(spent)+c.MPRegenPerSecond*seg, 0), float64(c.MPMax))
		bps := int32(num.MulF(mp/float64(c.MPMax), num.BPSScale))
		out = append(out, &pb.ResourcePoint{TMs: int64(i+1) * int64(sim.ResourceBucket), MpBps: bps})
	}
	return out
}

// manualOutputs adds the eight manuals' 60 s dummy output and sustain
// (shj-sim rotation; 04 §9, §9.1, §9.2) to a CalcSkillCost response.
func manualOutputs(c *call, env *Env, req *pb.CalcSkillCostRequest, resp *pb.CalcSkillCostResponse) error {
	ce, err := c.combatEnv(env)
	if err != nil {
		return err
	}
	ref := ce.Ruler.Rotation.Reference
	if r := req.GetReferenceManualId(); r != "" {
		ref = build.ManualID(r)
	}
	if _, ok := ce.Kit.Manuals[ref]; !ok {
		return invalid("unknown manual "+string(ref), "reference_manual_id")
	}
	outs, err := sim.ManualOutputs(ce, sim.CombatOptions{Seed: c.seed, Seeds: rotationSeeds})
	if err != nil {
		return internalErr(err.Error())
	}
	var refDPS float64
	for _, o := range outs {
		if o.Manual == ref {
			refDPS = o.DPS
		}
	}
	for _, o := range outs {
		mo := &pb.ManualOutput{ManualId: string(o.Manual), CoefficientPerSecondMicro: toMicro(o.Coef), WithEquipmentMicro: toMicro(o.Coef * o.AttackRatio)}
		if refDPS > 0 {
			mo.RatioVsReferenceBps = int32(num.MulF(o.DPS/refDPS, num.BPSScale) + 0.5)
		}
		if t, ok := ce.Ruler.Rotation.Targets[o.Manual]; ok {
			mo.TargetMinBps, mo.TargetMaxBps = int32(t[0]), int32(t[1])
			mo.WithinTarget = mo.RatioVsReferenceBps >= mo.TargetMinBps && mo.RatioVsReferenceBps <= mo.TargetMaxBps
		}
		resp.ManualOutputs = append(resp.ManualOutputs, mo)
		resp.ManualSustains = append(resp.ManualSustains, &pb.ManualSustain{ManualId: string(o.Manual), MpSpendPerSecondMicro: toMicro(o.MPSpentPerSecond),
			MpRegenPerSecondMicro: toMicro(o.MPRegenPerSecond), DepletionMs: o.DepletionMillis()})
	}
	return nil
}
