package sim

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// GrowthMode is a play pattern of shj-sim growth (06 §12.1).
type GrowthMode string

// Growth modes: manual only; auto battle first (its daily budget) then
// manual; manual plus offline meditation at its cap; the same with the
// monthly pass; manual for a character who starts late and gets catchup.
const (
	ModeManual      GrowthMode = "manual"
	ModeAuto        GrowthMode = "auto"
	ModeOffline     GrowthMode = "offline"
	ModeOfflinePass GrowthMode = "offline_pass"
	ModeCatchup     GrowthMode = "catchup"
)

// Scenario assumptions of shj-sim growth. They describe players, not game
// rules: daily effective hours (06 §12.1), the day-to-day spread of a
// character's hours, and how late the catchup character starts.
var (
	GrowthDailyHours = []int64{500, 1000, 1500, 2000, 4000} // milli-hours
	AllGrowthModes   = []GrowthMode{ModeManual, ModeAuto, ModeOffline, ModeOfflinePass, ModeCatchup}
	// GrowthJitterBPS: each day's hours are uniform in mean × (1 ± jitter).
	GrowthJitterBPS int64 = 5000
	// CatchupLagDays: the catchup character starts this many days after the
	// server; the server median follows the 1.5-hour pure-online reference.
	CatchupLagDays = 60
	// catchupReferenceMilliHours is that reference's daily hours.
	catchupReferenceMilliHours int64 = 1500
	// DefaultGrowthCharacters is the virtual characters per scenario.
	DefaultGrowthCharacters int64 = 2000
	growthMaxDays                 = 20_000
)

const (
	msPerHour      = int64(time.Hour / time.Millisecond)
	msPerDay       = 24 * msPerHour
	msPerMilliHour = msPerHour / 1000
)

// GrowthInput is shj-sim growth's input.
type GrowthInput struct {
	Realm      realm.Params
	Seed       uint64
	Characters int64
	Gaps       []string // realm binding gaps, listed in the report ("待参数")
}

// GrowthScenario is one daily-hours and mode combination.
type GrowthScenario struct {
	DailyMilliHours int64
	Mode            GrowthMode
	// AutoShareBPS, when set, replaces the auto mode's split: this share of
	// the online time is auto battle, capped by the daily budget.
	AutoShareBPS int64
	// MedianNode, when set, is a fixed server median for catchup.
	MedianNode build.Node
	// TargetNode, when set, stops the simulation at that node.
	TargetNode build.Node
}

func (s GrowthScenario) name() string {
	return fmt.Sprintf("%sh %s", f64(float64(s.DailyMilliHours)/1000), s.Mode)
}

// NodeArrival is the arrival day of one node across virtual characters.
type NodeArrival struct {
	Node               build.Node
	Realm              build.RealmID
	DesignStdMH        int64 // cumulative standard milli-hours of 06 §6 (StdMilliHoursToNext)
	Required           int64 // cultivation of the step into this node
	P10, P50, P90, P99 float64
	// Effective online hours spent until arrival.
	EffP10, EffP50, EffP90, EffP99 float64
}

// growthWorld holds the per-run constants.
type growthWorld struct {
	p    realm.Params
	cal  clock.Calendar
	day0 time.Time
	ref  []int // reference arrival day per node index (catchup median)
}

func newGrowthWorld(p realm.Params) (*growthWorld, error) {
	if len(p.Nodes) < 2 {
		return nil, fmt.Errorf("sim: realm has %d nodes", len(p.Nodes))
	}
	cal, err := clock.NewCalendar(time.UTC, 5*time.Hour)
	if err != nil {
		return nil, err
	}
	return &growthWorld{p: p, cal: cal, day0: time.Date(2026, 1, 1, 5, 0, 0, 0, time.UTC)}, nil
}

// GrowthArrivals simulates one scenario for in.Characters characters and
// returns the P10, P50 and P90 arrival day of every node after the first.
func GrowthArrivals(in GrowthInput, sc GrowthScenario) ([]NodeArrival, error) {
	w, err := newGrowthWorld(in.Realm)
	if err != nil {
		return nil, err
	}
	if sc.Mode == ModeCatchup && sc.MedianNode == 0 {
		ref, err := w.run(GrowthScenario{DailyMilliHours: catchupReferenceMilliHours, Mode: ModeManual}, nil, 0)
		if err != nil {
			return nil, err
		}
		w.ref = ref
	}
	n := in.Characters
	days := make([][]int, len(in.Realm.Nodes))
	eff := make([][]int64, len(in.Realm.Nodes))
	collect := func(arr []int, effMs []int64) {
		for i := range arr {
			days[i] = append(days[i], arr[i])
			eff[i] = append(eff[i], effMs[i])
		}
	}
	if n == 0 {
		arr, effMs, err := w.runEff(sc, nil, CatchupLagDays)
		if err != nil {
			return nil, err
		}
		collect(arr, effMs)
		return w.percentiles(sc, days, eff)
	}
	if n < 0 {
		n = DefaultGrowthCharacters
	}
	for c := range n {
		r := rng.NewGen(in.Seed*1_000_003+uint64(c)+1, uint64(sc.DailyMilliHours)<<8|uint64(modeIndex(sc.Mode)))
		arr, effMs, err := w.runEff(sc, r, CatchupLagDays)
		if err != nil {
			return nil, err
		}
		collect(arr, effMs)
	}
	return w.percentiles(sc, days, eff)
}

func modeIndex(m GrowthMode) int {
	for i, x := range AllGrowthModes {
		if x == m {
			return i
		}
	}
	return len(AllGrowthModes)
}

func (w *growthWorld) percentiles(sc GrowthScenario, days [][]int, eff [][]int64) ([]NodeArrival, error) {
	var out []NodeArrival
	var cum int64
	for i := 1; i <= w.lastIndex(sc); i++ {
		mh, err := realm.StdMilliHoursToNext(w.p, w.p.Nodes[i-1].Node)
		if err != nil {
			return nil, err
		}
		cum += mh
		d := days[i]
		sort.Ints(d)
		e := make([]int, len(eff[i]))
		for k, ms := range eff[i] {
			e[k] = int(ms / msPerMilliHour)
		}
		sort.Ints(e)
		out = append(out, NodeArrival{Node: w.p.Nodes[i].Node, Realm: w.p.Nodes[i].Realm, DesignStdMH: cum, Required: w.p.Nodes[i-1].CultivationRequired,
			P10: pct(d, 10), P50: pct(d, 50), P90: pct(d, 90), P99: pct(d, 99),
			EffP10: pct(e, 10) / 1000, EffP50: pct(e, 50) / 1000, EffP90: pct(e, 90) / 1000, EffP99: pct(e, 99) / 1000})
	}
	return out, nil
}

// pct is the nearest-rank percentile.
func pct(sorted []int, q int) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := int(math.Ceil(float64(q)/100*float64(len(sorted)))) - 1
	return float64(sorted[min(max(i, 0), len(sorted)-1)])
}

// character is one virtual character's progress.
type character struct {
	idx    int   // node index
	have   int64 // cultivation toward the next node
	online int64 // effective online ms so far
	auto   realm.AutoBattleState
	effAt  []int64
}

// lastIndex is the node index the scenario stops at.
func (w *growthWorld) lastIndex(sc GrowthScenario) int {
	last := len(w.p.Nodes) - 1
	if sc.TargetNode > 0 {
		for i, n := range w.p.Nodes {
			if n.Node == sc.TargetNode {
				return min(max(i, 1), last)
			}
		}
	}
	return last
}

// run returns the arrival day (1-based day of reaching) of every node
// index; r == nil plays exactly the mean hours.
func (w *growthWorld) run(sc GrowthScenario, r *rng.Source, lag int) ([]int, error) {
	arr, _, err := w.runEff(sc, r, lag)
	return arr, err
}

// runEff is run plus the effective online ms at each arrival.
func (w *growthWorld) runEff(sc GrowthScenario, r *rng.Source, lag int) ([]int, []int64, error) {
	arr := make([]int, len(w.p.Nodes))
	ch := character{effAt: make([]int64, len(w.p.Nodes))}
	last := w.lastIndex(sc)
	for day := 0; ch.idx < last; day++ {
		if day >= growthMaxDays {
			return nil, nil, fmt.Errorf("sim: %s does not reach the last node in %d days", sc.name(), growthMaxDays)
		}
		if err := w.playDay(&ch, sc, r, day, lag, arr); err != nil {
			return nil, nil, err
		}
	}
	return arr, ch.effAt, nil
}

// playDay spends one day: online time (auto first in auto mode), then the
// offline meditation credit of the rest of the day.
func (w *growthWorld) playDay(ch *character, sc GrowthScenario, r *rng.Source, day, lag int, arr []int) error {
	online := w.dailyMs(sc.DailyMilliHours, r)
	start := w.day0.Add(time.Duration(day) * 24 * time.Hour)
	pass := sc.Mode == ModeOfflinePass
	autoMs := int64(0)
	switch {
	case sc.AutoShareBPS > 0:
		autoMs = min(online*sc.AutoShareBPS/num.BPSScale, int64(w.p.Cultivation.Auto.DailyBudget))
	case sc.Mode == ModeAuto:
		autoMs = min(online, int64(w.p.Cultivation.Auto.DailyBudget))
	}
	segs := []segment{{kind: segAuto, ms: autoMs}, {kind: segManual, ms: online - autoMs}}
	if sc.Mode == ModeOffline || sc.Mode == ModeOfflinePass {
		credit, err := w.offlineCredit(start.Add(time.Duration(online)*time.Millisecond), start.Add(24*time.Hour), pass)
		if err != nil {
			return err
		}
		segs = append(segs, segment{kind: segOffline, ms: credit})
	}
	for _, s := range segs {
		if err := w.spend(ch, s, sc, day, lag, pass, start, arr); err != nil {
			return err
		}
	}
	return nil
}

func (w *growthWorld) dailyMs(meanMilliHours int64, r *rng.Source) int64 {
	mean := meanMilliHours * msPerMilliHour
	if r == nil || GrowthJitterBPS == 0 {
		return mean
	}
	spread := mean * GrowthJitterBPS / num.BPSScale
	return min(mean-spread+int64(r.Uint64N(uint64(2*spread+1))), msPerDay)
}

// offlineCredit is the standard time realm.OfflineAccrual credits for the
// offline part of a day.
func (w *growthWorld) offlineCredit(from, to time.Time, pass bool) (int64, error) {
	if !to.After(from) {
		return 0, nil
	}
	in := realm.OfflineInput{Calendar: w.cal, Start: from, End: to, StdPerHour: 1}
	if pass {
		in.PassExpiresAt = to.Add(24 * time.Hour)
	}
	res, err := realm.OfflineAccrual(w.p, in)
	if err != nil {
		return 0, err
	}
	var credit int64
	for _, d := range res.Days {
		credit += int64(d.CreditedStd)
	}
	return credit, nil
}

type segKind int

const (
	segManual segKind = iota
	segAuto
	segOffline
)

type segment struct {
	kind segKind
	ms   int64
}

// spend converts a segment into cultivation node by node; a segment that
// finishes a node is split in proportion and the rest goes on at the next
// node's rate.
func (w *growthWorld) spend(ch *character, s segment, sc GrowthScenario, day, lag int, pass bool, at time.Time, arr []int) error {
	ms := s.ms
	last := w.lastIndex(sc)
	online := s.kind != segOffline
	for ms > 0 && ch.idx < last {
		node := w.p.Nodes[ch.idx]
		gain, err := w.grant(ch, s.kind, node, ms, w.catchup(sc, day, lag, node.Node), pass, at)
		if err != nil {
			return err
		}
		need := node.CultivationRequired - ch.have
		if gain < need {
			ch.have += gain
			if online {
				ch.online += ms
			}
			return nil
		}
		used := max(int64(math.Ceil(float64(ms)*float64(need)/float64(gain))), 1)
		ms -= used
		if online {
			ch.online += used
		}
		ch.have = 0
		ch.idx++
		arr[ch.idx] = day + 1
		ch.effAt[ch.idx] = ch.online
	}
	if online && ms > 0 {
		ch.online += ms
	}
	return nil
}

// grant is the cultivation of ms at node through the realm formulas:
// KillCultivation for online time (catchup and the pass apply),
// AutoBattleYield for auto time, the standard speed for offline credit.
func (w *growthWorld) grant(ch *character, k segKind, node realm.NodeRow, ms int64, catchup num.BPS, pass bool, at time.Time) (int64, error) {
	std := w.std(node.Realm)
	base, err := num.MulDiv(std, ms, msPerHour, num.Floor)
	if err != nil {
		return 0, err
	}
	switch k {
	case segOffline:
		return base, nil
	case segAuto:
		y, err := realm.AutoBattleYield(w.p, w.cal, ch.auto, at, realm.ManualYield{Cultivation: base})
		if err != nil {
			return 0, err
		}
		ch.auto = y.State
		return y.Cultivation, nil
	}
	res, err := realm.KillCultivation(w.p, realm.KillInput{Source: realm.SourceKill, Base: base, Catchup: catchup, PassActive: pass})
	if err != nil {
		return 0, err
	}
	return res.Total, nil
}

func (w *growthWorld) std(id build.RealmID) int64 {
	for _, r := range w.p.Realms {
		if r.Realm == id {
			return r.StdCultivationPerHour
		}
	}
	return 0
}

// catchup is CatchupBonus against the server median: the node of the
// reference character CatchupLagDays + day days after the server opened.
func (w *growthWorld) catchup(sc GrowthScenario, day, lag int, node build.Node) num.BPS {
	if sc.Mode != ModeCatchup {
		return 0
	}
	if sc.MedianNode > 0 {
		return realm.CatchupBonus(w.p, sc.MedianNode, node)
	}
	if len(w.ref) == 0 {
		return 0
	}
	median := w.p.Nodes[0].Node
	for i, d := range w.ref {
		if i > 0 && d <= lag+day {
			median = w.p.Nodes[i].Node
		}
	}
	return realm.CatchupBonus(w.p, median, node)
}
