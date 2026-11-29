package sim

import (
	"fmt"
	"hash/fnv"
	"math"
	"runtime"
	"slices"
	"sort"
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// PartyMode is how a virtual character groups (23 §10).
type PartyMode string

// Party modes: solo fights normal monsters, elites and caves; a fixed party
// adds region bosses and the weekly team bosses; a sect plays like a fixed
// party in P0 (宗门分配在 P6 再细分).
const (
	PartySolo  PartyMode = "solo"
	PartyFixed PartyMode = "fixed"
	PartySect  PartyMode = "sect"
)

// TargetKind selects what a graduation target checks.
type TargetKind string

// Target kinds: the band's full equipment conditions; only its set
// condition (the P0-G08 review items); one named slot (the analytic check).
const (
	TargetFull TargetKind = "full"
	TargetSet  TargetKind = "set"
	TargetSlot TargetKind = "slot"
)

// GradTarget is one band (G1 per realm, G2, G3) and what to check.
type GradTarget struct {
	Band  build.Band
	Realm build.RealmID
	Kind  TargetKind
	Slot  build.SlotID // TargetSlot only
}

func (t GradTarget) name() string {
	s := string(t.Band) + "." + string(t.Realm)
	if t.Kind == TargetSet {
		s += ".set"
	}
	return s
}

// GradScenario holds the behaviour assumptions of one graduation run. They
// describe players and content cadence, not game rules, and are printed in
// the report header (07_qa/02 §7.2: model output is not player fact).
type GradScenario struct {
	Name            string
	DailyMilliHours int64
	Party           PartyMode
	TradeBPS        int64   // share of characters that use the market
	AutoShareBPS    int64   // share of normal and elite kills in auto battle
	ClassWeights    []int64 // population per class (bps), nil = uniform
	// Encounters per effective hour (milli): elites (00 §3.3 "每小时1只精英
	// 等价"), cave bosses and region bosses (fixed party only).
	ElitePerKiloHour, CavePerKiloHour, RegionPerKiloHour int64
	RaidWeeklyCap                                        int64 // -1 = weekly_rare_reward_cap
	MarketFillBPS                                        int64 // share of listed surplus that fills
	SetChanceBPS                                         int64 // 0 = configuration (required-rate search)
	NormalOnly                                           bool
}

// Scenario defaults (23 §10: 1/2/4 小时日活, 交易参与率 0/40/80%, 手动与
// 自动比例, 四职业人口 15%–35% 偏移).
var (
	GradDailyHours   = []int64{1000, 2000, 4000}
	GradTradeBPS     = []int64{0, 4000, 8000}
	GradAutoShareBPS = []int64{0, 3000, 6000}
	GradSkewWeights  = []int64{3500, 2500, 2500, 1500}
	GradElitePerHour = []int64{1000, 2000, 4000}
	// GradCaveTier is the cave tier a band farms (23 §9.1: G1 黄级, G2 玄级).
	GradCaveTier = map[build.Band]string{build.BandG1: "HUANG", build.BandG2: "XUAN", build.BandG3: "DI"}
	// TeachingSlots are the main-quest teaching items of the first realm
	// (23 §7.3: 门派武器、道袍).
	TeachingSlots = []build.SlotID{"weapon", "robe"}
	// DefaultGradCharacters is the base scenario's virtual characters;
	// sensitivity rows use a tenth (at least gradMinSensitivity).
	DefaultGradCharacters int64 = 2000
	gradMinSensitivity    int64 = 500
	// gradCapFactor: a character not done by this many target P50s is
	// counted as not reaching the band (reported as "> cap").
	gradCapFactor = 50.0
)

// BaseGradScenario is the base scenario of the report.
func BaseGradScenario() GradScenario {
	return GradScenario{Name: "base", DailyMilliHours: 2000, Party: PartyFixed, TradeBPS: 4000, ElitePerKiloHour: 1000,
		CavePerKiloHour: 250, RegionPerKiloHour: 250, RaidWeeklyCap: -1, MarketFillBPS: 8000}
}

// GraduationInput is what shj-sim graduation reads.
type GraduationInput struct {
	Loot       loot.Params
	Econ       econ.Params
	Forge      forge.Params
	Realm      realm.Params
	Bands      []bind.GraduationBand
	Caps       bind.BossCaps
	Cond       CondData // the six-condition data (DEC-2026-099: one band judgement)
	Seed       uint64
	Characters int64
	// refJudge selects the reference judgement path (tests, P1-D21): every
	// equipment mask judged after every improvement, without pruning.
	refJudge bool
}

// NewGraduationInput collects the inputs from the bound packages and the
// snapshot.
func NewGraduationInput(b bind.Bundle, src bind.Source) (GraduationInput, error) {
	for _, p := range []bind.Package{bind.Loot, bind.Econ, bind.Forge, bind.Realm} {
		if err := b.Err(p); err != nil {
			return GraduationInput{}, err
		}
	}
	bands, err := bind.GraduationBands(src)
	if err != nil {
		return GraduationInput{}, err
	}
	caps, err := bind.GraduationBossCaps(src)
	if err != nil {
		return GraduationInput{}, err
	}
	cond, err := readCondData(b.Loot.Params, src)
	if err != nil {
		return GraduationInput{}, err
	}
	return GraduationInput{Loot: b.Loot.Params, Econ: b.Econ.Params, Forge: b.Forge.Params, Realm: b.Realm.Params, Bands: bands, Caps: caps, Cond: cond}, nil
}

// Targets lists G1 for every realm, then G2 and G3 at their judge realms.
func (in GraduationInput) Targets() ([]GradTarget, error) {
	var out []GradTarget
	for _, r := range in.Econ.Realms {
		out = append(out, GradTarget{Band: build.BandG1, Realm: r.Realm, Kind: TargetFull})
	}
	for _, b := range []build.Band{build.BandG2, build.BandG3} {
		bd, err := in.band(b)
		if err != nil {
			return nil, err
		}
		out = append(out, GradTarget{Band: b, Realm: bd.JudgeRealm, Kind: TargetFull})
	}
	return out, nil
}

func (in GraduationInput) band(b build.Band) (bind.GraduationBand, error) {
	for _, x := range in.Bands {
		if x.Band == b {
			return x, nil
		}
	}
	return bind.GraduationBand{}, fmt.Errorf("sim: build_band has no %s", b)
}

// Pct are effective-hour percentiles; +Inf means not reached by the cap.
type Pct struct{ P10, P50, P90, P99 float64 }

// SlotStat is one slot's part in the completions.
type SlotStat struct {
	Slot      build.SlotID
	LastShare float64 // share of characters whose last needed item was this slot
	P50       float64 // P50 hour this slot's counted item arrived
}

// CycleResult is one target's outcome under one scenario.
type CycleResult struct {
	Target             GradTarget
	Hours, Items       Pct // final (items and enhancement) and items only
	Reached            float64
	ByTargetP50        float64 // share of characters done by the target P50
	CapHours           float64
	TargetP50          float64
	TargetP90          float64
	Materials, Stone   int64 // enhancement materials and actual stone
	AuditNode          build.Node
	EnhanceHours       float64
	ShareDesign        float64 // enhancement hours ÷ design P50 (CBT-B07)
	ShareSim           float64 // enhancement hours ÷ max(simulated P50, target P50) (DEC-2026-102)
	ShareP90Cons       float64 // materials ÷ conservative flow ÷ design P90
	ShareMin, ShareMax float64
	ShareWithin        bool
	ShareSimWithin     bool    // ShareSim inside the red line (DEC-2026-099)
	MaterialBound      float64 // share of characters bound by enhancement
	Sources            map[string]float64
	Slots              []SlotStat
	MeanHours          float64 // mean final hours of characters that reached
	MeanSpend, MeanTax float64 // market purchases and their trade tax per character
	ClassP50           map[build.ClassID]float64
	UniqueP50          float64 // G3: first usable unique
}

// GraduationCycles runs every target under one scenario.
func GraduationCycles(in GraduationInput, sc GradScenario, targets []GradTarget) ([]CycleResult, error) {
	out := make([]CycleResult, 0, len(targets))
	for _, tg := range targets {
		r, err := runTarget(in, sc, tg)
		if err != nil {
			return nil, fmt.Errorf("sim: %s %s: %w", sc.Name, tg.name(), err)
		}
		out = append(out, r)
	}
	return out, nil
}

// runTarget runs one target: a band target (full or set) on the band
// judgement (DEC-2026-099), the analytic single-slot target on its own.
func runTarget(in GraduationInput, sc GradScenario, tg GradTarget) (CycleResult, error) {
	if tg.Kind != TargetSlot {
		return runBandTarget(in, sc, tg)
	}
	w, err := newGradWorld(in, sc, tg)
	if err != nil {
		return CycleResult{}, err
	}
	n := in.Characters
	if n <= 0 {
		n = DefaultGradCharacters
	}
	res := make([]charResult, n)
	key := scenarioKey(sc, tg)
	workers := min(int64(runtime.GOMAXPROCS(0)), n)
	var wg sync.WaitGroup
	for k := range workers {
		wg.Add(1)
		go func(k int64) {
			defer wg.Done()
			for c := k; c < n; c += workers {
				r := rng.NewGen(in.Seed*1_000_003+uint64(c)+1, key)
				res[c] = w.simulate(r)
			}
		}(k)
	}
	wg.Wait()
	return w.aggregate(res)
}

func scenarioKey(sc GradScenario, tg GradTarget) uint64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%+v|%+v", sc, tg)
	return h.Sum64()
}

// pctF is the nearest-rank percentile of sorted values.
func pctF(sorted []float64, q int) float64 {
	if len(sorted) == 0 {
		return math.Inf(1)
	}
	i := int(math.Ceil(float64(q)/100*float64(len(sorted)))) - 1
	return sorted[min(max(i, 0), len(sorted)-1)]
}

func pctOf(v []float64) Pct {
	s := slices.Clone(v)
	sort.Float64s(s)
	return Pct{P10: pctF(s, 10), P50: pctF(s, 50), P90: pctF(s, 90), P99: pctF(s, 99)}
}

// targetHours is the band's design P50 and P90 in hours (00 §5).
func targetHours(p econ.Params, tg GradTarget) (float64, float64, error) {
	ts, err := econ.GraduationTargets(p)
	if err != nil {
		return 0, 0, err
	}
	for _, t := range ts {
		if t.Band == tg.Band && (t.Band != build.BandG1 || t.Realm == tg.Realm) {
			return float64(t.P50) / 1000, float64(t.P90) / 1000, nil
		}
	}
	return 0, 0, fmt.Errorf("no target for %s", tg.name())
}

// enhancement is the band's enhancement audit: the audit row in the realm
// when there is one (22 §2.1.1), otherwise the full set from +0 to the
// band's level at the realm's last node.
type enhancement struct {
	mats, stone int64
	node        build.Node // audit row node, 0 when none
	share       econ.ShareResult
}

func bandEnhancement(in GraduationInput, tg GradTarget, bd bind.GraduationBand) (enhancement, error) {
	rr, err := econRealm(in.Econ, tg.Realm)
	if err != nil {
		return enhancement{}, err
	}
	for _, a := range in.Econ.Cycle.Audits {
		if a.Band != tg.Band || a.Node < rr.FirstNode || a.Node > rr.LastNode {
			continue
		}
		sh, err := econ.EnhanceShare(in.Econ, in.Forge, a.Band, a.Node)
		if err != nil {
			return enhancement{}, err
		}
		cost, err := forge.SetEnhanceCost(in.Forge, a.Node, a.From, a.To)
		return enhancement{mats: sh.Materials, stone: cost.Stone, node: a.Node, share: sh}, err
	}
	cost, err := forge.SetEnhanceCost(in.Forge, rr.LastNode, 0, bd.Enhance)
	return enhancement{mats: cost.Materials, stone: cost.Stone}, err
}

func econRealm(p econ.Params, id build.RealmID) (econ.RealmRow, error) {
	for _, r := range p.Realms {
		if r.Realm == id {
			return r, nil
		}
	}
	return econ.RealmRow{}, fmt.Errorf("no realm %q", id)
}

func forgeFlow(p econ.Params) (float64, float64, error) {
	f, c, err := econ.ForgeFlow(p)
	if err == nil && (f <= 0 || c <= 0) {
		err = fmt.Errorf("forge flow %d/%d", f, c)
	}
	return float64(f), float64(c), err
}

func bpsF(v int64) float64 { return float64(v) / float64(num.BPSScale) }
