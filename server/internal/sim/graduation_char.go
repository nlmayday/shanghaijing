package sim

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// gradChar is one virtual character of the analytic single-slot target
// (TargetSlot): the hour its slot first got an item. Band targets run on
// condWorld and the band judgement (DEC-2026-099).
type gradChar struct {
	w        *gradWorld
	class    int8
	gradeAt  [maxSlots]float64
	gradeSrc [maxSlots]srcKind
}

// charResult is what aggregation keeps of one character.
type charResult struct {
	items   float64 // hours until the item conditions held; +Inf = not by the cap
	soul    float64 // hours until the soul condition held (full targets)
	class   int8
	last    int8
	src     [nSrc]int16
	slotAt  [maxSlots]float64
	spend   int64
	tax     int64
	unique  float64
	counted bool
}

var inf = math.Inf(1)

func (w *gradWorld) newChar(class int8) *gradChar {
	ch := &gradChar{w: w, class: class}
	for i := range ch.gradeAt {
		ch.gradeAt[i] = inf
	}
	return ch
}

// offer records the first item of the target slot.
func (ch *gradChar) offer(o gradOutcome, t float64, src srcKind) bool {
	w := ch.w
	if o.slot == w.weapon && o.class != ch.class {
		return false
	}
	if o.slot == w.target && o.grade >= w.need && math.IsInf(ch.gradeAt[o.slot], 1) {
		ch.gradeAt[o.slot], ch.gradeSrc[o.slot] = t, src
		return true
	}
	return false
}

// simulate plays one character until the target slot holds an item or
// the cap passes.
func (w *gradWorld) simulate(r *rng.Source) charResult {
	class, _ := r.WeightedPick(w.classW)
	ch := w.newChar(int8(class))
	trader := w.sc.TradeBPS > 0 && r.Uint64N(10_000) < uint64(w.sc.TradeBPS)
	total := w.ownRate
	if trader {
		total += w.mktRate
	}
	nextRaid, raidN := w.raidAt(0), int64(0)
	t := 0.0
	var got []gradOutcome
	for {
		dt := inf
		if total > 0 {
			dt = -math.Log(1-r.Float64()) / total
		}
		if math.IsInf(dt, 1) && math.IsInf(nextRaid, 1) {
			return charResult{items: inf, class: ch.class, unique: inf}
		}
		got = got[:0]
		src := srcRaid
		if nextRaid <= t+dt {
			t = nextRaid
			raidN++
			nextRaid = w.raidAt(raidN)
			got = w.raidDraws(r, got)
		} else {
			t += dt
			var o gradOutcome
			var hit bool
			if o, src, hit = w.streamDraw(r, ch, trader); hit {
				got = append(got, o)
			}
		}
		if t > w.capH {
			return charResult{items: inf, class: ch.class, unique: inf}
		}
		for _, o := range got {
			if ch.offer(o, t, src) {
				return ch.result(t)
			}
		}
	}
}

func (ch *gradChar) result(t float64) charResult {
	res := charResult{items: t, class: ch.class, last: ch.w.target, unique: inf, counted: true}
	for i := range res.slotAt {
		res.slotAt[i] = inf
	}
	res.slotAt[ch.w.target] = t
	res.src[ch.gradeSrc[ch.w.target]]++
	return res
}

// raidAt is the hour of the n-th team-boss kill: the weekly cap spread
// evenly over each week's effective hours.
func (w *gradWorld) raidAt(n int64) float64 {
	if w.raidWeek <= 0 {
		return inf
	}
	week, j := n/w.raidWeek, n%w.raidWeek
	return (float64(week) + float64(j+1)/float64(w.raidWeek+1)) * w.weekHours
}

// raidDraws appends every relevant equipment roll of one team-boss kill
// (10 §10.1: four draws per kill, each kept on its own).
func (w *gradWorld) raidDraws(r *rng.Source, out []gradOutcome) []gradOutcome {
	opt := w.raids[r.IntN(len(w.raids))]
	for range opt.rolls {
		if opt.tab.rel > 0 && r.Float64() < opt.draw*opt.tab.rel {
			out = append(out, opt.tab.pick(r.Float64()))
		}
	}
	return out
}

// streamDraw picks the source of the next Poisson event (own or market).
func (w *gradWorld) streamDraw(r *rng.Source, ch *gradChar, trader bool) (gradOutcome, srcKind, bool) {
	total := w.ownRate
	if trader {
		total += w.mktRate
	}
	x := r.Float64() * total
	if x < w.ownRate || !trader {
		s := pickSource(w.own, x)
		return s.tab.pick(r.Float64()), s.kind, true
	}
	s := pickSource(w.market, x-w.ownRate)
	o, ok := w.relabel(s.tab.pick(r.Float64()), s.sets, ch.class, r)
	return o, srcTrade, ok
}

func pickSource(ss []gradSource, x float64) gradSource {
	for _, s := range ss {
		if x < s.rate {
			return s
		}
		x -= s.rate
	}
	return ss[len(ss)-1]
}

// aggregate turns the character results into a CycleResult.
func (w *gradWorld) aggregate(res []charResult) (CycleResult, error) {
	cr := CycleResult{Target: w.tg, CapHours: w.capH, TargetP50: w.t50, TargetP90: w.t90, Materials: w.enh.mats, Stone: w.enh.stone,
		AuditNode: w.enh.node, EnhanceHours: float64(w.enh.mats) / w.flow, Sources: map[string]float64{}, ClassP50: map[build.ClassID]float64{}}
	if w.tg.Kind == TargetSlot || w.tg.Kind == TargetSet {
		cr.EnhanceHours = 0
	}
	final, items, uniq := make([]float64, len(res)), make([]float64, len(res)), make([]float64, len(res))
	byClass := map[int8][]float64{}
	var reached, bound int
	var srcTotal float64
	var srcSum [nSrc]float64
	var hoursSum, spend, tax float64
	for i, r := range res {
		items[i], uniq[i] = r.items, r.unique
		final[i] = math.Max(math.Max(r.items, cr.EnhanceHours), r.soul)
		if final[i] > w.capH {
			final[i] = inf
		}
		byClass[r.class] = append(byClass[r.class], final[i])
		spend += float64(r.spend)
		tax += float64(r.tax)
		if !r.counted || math.IsInf(final[i], 1) {
			continue
		}
		reached++
		hoursSum += final[i]
		if cr.EnhanceHours > math.Max(r.items, r.soul) {
			bound++
		}
		for k, n := range r.src {
			srcSum[k] += float64(n)
			srcTotal += float64(n)
		}
	}
	cr.Hours, cr.Items, cr.UniqueP50 = pctOf(final), pctOf(items), pctOf(uniq).P50
	by := 0
	for _, f := range final {
		if f <= w.t50 {
			by++
		}
	}
	cr.ByTargetP50 = float64(by) / float64(len(final))
	n := float64(len(res))
	cr.Reached, cr.MaterialBound, cr.MeanSpend, cr.MeanTax = float64(reached)/n, float64(bound)/math.Max(float64(reached), 1), spend/n, tax/n
	if reached > 0 {
		cr.MeanHours = hoursSum / float64(reached)
	}
	for k := range nSrc {
		if srcTotal > 0 && srcSum[k] > 0 {
			cr.Sources[srcNames[k]] = srcSum[k] / srcTotal
		}
	}
	for c, v := range byClass {
		cr.ClassP50[w.p.Classes[c]] = pctOf(v).P50
	}
	cr.Slots = w.slotStats(res, reached)
	w.shares(&cr)
	return cr, nil
}

func (w *gradWorld) slotStats(res []charResult, reached int) []SlotStat {
	var out []SlotStat
	for s, sw := range w.p.Slots {
		var at []float64
		last := 0
		for _, r := range res {
			if !r.counted {
				continue
			}
			if !math.IsInf(r.slotAt[s], 1) {
				at = append(at, r.slotAt[s])
			}
			if int(r.last) == s {
				last++
			}
		}
		if len(at) == 0 {
			continue
		}
		out = append(out, SlotStat{Slot: sw.Slot, LastShare: float64(last) / math.Max(float64(reached), 1), P50: pctOf(at).P50})
	}
	return out
}

// EnhanceShare is the enhancement share of 00 §9 item 4 (DEC-2026-102):
// enhancement hours ÷ max(simulated P50, 00 §5 target P50). A band that
// finishes faster than its target is judged on the target. It is 0 when
// the simulated P50 is not finite (nobody reached the band).
func EnhanceShare(enhanceHours, simP50, targetP50 float64) float64 {
	if math.IsInf(simP50, 1) || math.IsNaN(simP50) || simP50 <= 0 {
		return 0
	}
	if d := math.Max(simP50, targetP50); d > 0 {
		return enhanceHours / d
	}
	return 0
}

// shares fills the enhancement shares (00 §9 item 4): at the design P50
// (the rules' audit when the realm has an audit row) and at the simulated
// P50.
func (w *gradWorld) shares(cr *CycleResult) {
	red := w.in.Econ.Cycle.Redlines[w.tg.Band]
	cr.ShareMin, cr.ShareMax = red.Min.Float64(), red.Max.Float64()
	if cr.EnhanceHours == 0 {
		return
	}
	if w.enh.node != 0 {
		cr.ShareDesign, cr.ShareP90Cons, cr.ShareWithin = w.enh.share.P50Share, w.enh.share.P90ConservativeShare, w.enh.share.Within
	} else {
		cr.ShareDesign = float64(w.enh.mats) / w.flow / w.t50
		cr.ShareP90Cons = float64(w.enh.mats) / w.cons / w.t90
		cr.ShareWithin = cr.ShareDesign >= cr.ShareMin && cr.ShareDesign <= cr.ShareMax && cr.ShareP90Cons <= cr.ShareMax
	}
	cr.ShareSim = EnhanceShare(cr.EnhanceHours, cr.Hours.P50, cr.TargetP50)
	cr.ShareSimWithin = cr.ShareSim >= cr.ShareMin && cr.ShareSim <= cr.ShareMax
}
