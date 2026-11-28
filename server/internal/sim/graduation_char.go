package sim

import (
	"math"
	"math/bits"
	"slices"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// gradChar is one virtual character's progress toward a target.
type gradChar struct {
	w        *gradWorld
	class    int8
	gradeAt  [maxSlots]float64
	gradeSrc [maxSlots]srcKind
	setMask  []uint16
	setAt    [][maxSlots]float64
	setSrc   [][maxSlots]srcKind
	eqMask   uint16 // slots holding an equivalent loose piece (DEC-2026-093)
	eqAt     [maxSlots]float64
	eqSrc    [maxSlots]srcKind
	unique   float64
	spend    int64
	tax      int64
}

// charResult is what aggregation keeps of one character.
type charResult struct {
	items   float64 // hours until the item conditions held; +Inf = not by the cap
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
	ch := &gradChar{w: w, class: class, unique: inf, setMask: make([]uint16, len(w.p.Sets)),
		setAt: make([][maxSlots]float64, len(w.p.Sets)), setSrc: make([][maxSlots]srcKind, len(w.p.Sets))}
	for i := range ch.gradeAt {
		ch.gradeAt[i] = inf
	}
	return ch
}

// offer gives the character an item at hour t; it keeps it (and, for a
// market item, buys it) only when it advances the target.
func (ch *gradChar) offer(o gradOutcome, t float64, src srcKind) bool {
	w := ch.w
	if o.slot == w.weapon && o.class != ch.class {
		return false
	}
	improved := false
	if w.need >= 0 && o.grade >= w.need && math.IsInf(ch.gradeAt[o.slot], 1) {
		ch.gradeAt[o.slot], ch.gradeSrc[o.slot], improved = t, src, true
	}
	if w.equivalent(o) && ch.eqMask&(1<<o.slot) == 0 {
		ch.eqMask |= 1 << o.slot
		ch.eqAt[o.slot], ch.eqSrc[o.slot], improved = t, src, true
	}
	if o.set >= 0 && w.usableSet[ch.class][o.set] && ch.setMask[o.set]&(1<<o.slot) == 0 {
		ch.setMask[o.set] |= 1 << o.slot
		ch.setAt[o.set][o.slot], ch.setSrc[o.set][o.slot], improved = t, src, true
	}
	if o.unique >= 0 && w.usableUni[ch.class][o.unique] && math.IsInf(ch.unique, 1) {
		ch.unique, improved = t, true
	}
	return improved
}

func (ch *gradChar) gradeCount() int {
	n := 0
	for i := range ch.w.p.Slots {
		if !math.IsInf(ch.gradeAt[i], 1) {
			n++
		}
	}
	return n
}

// setPick is the set slots that satisfy the set condition.
type setPick struct {
	set  [2]int
	mask [2]uint16
}

// setOK checks the band's set rule over the usable sets (23 §3; 00 §5):
// four pieces of one set, or six of one set or four of one and two (or
// three) of another in other slots; at least MinTrueSet of the counted
// pieces are real set pieces (DEC-2026-095).
func (ch *gradChar) setOK(rule bind.SetRule) (bool, setPick) {
	pick := setPick{set: [2]int{-1, -1}}
	need := ch.w.bd.MinTrueSet
	switch rule {
	case bind.SetRuleFour:
		for s, m := range ch.masks() {
			if bits.OnesCount16(m) >= 4 && ch.realIn(s, m) >= need {
				pick.set[0], pick.mask[0] = s, m
				return true, pick
			}
		}
		return false, pick
	case bind.SetRuleSixOrMixed:
		return ch.sixOrMixed(need)
	}
	return true, pick
}

// realIn counts the real pieces of set s in mask m.
func (ch *gradChar) realIn(s int, m uint16) int {
	return bits.OnesCount16(m & ch.setMask[s])
}

// masks is, per set, the slots that count toward it: its own pieces plus
// equivalent loose pieces in its member slots (DEC-2026-093; 23 §3). An
// unusable set counts nothing.
func (ch *gradChar) masks() []uint16 {
	out := make([]uint16, len(ch.setMask))
	for s, m := range ch.setMask {
		if ch.w.usableSet[ch.class][s] {
			out[s] = m | ch.eqMask&ch.w.setSlots[s]
		}
	}
	return out
}

func (ch *gradChar) sixOrMixed(need int) (bool, setPick) {
	pick := setPick{set: [2]int{-1, -1}}
	masks := ch.masks()
	for a, ma := range masks {
		if bits.OnesCount16(ma) >= 6 && min(ch.realIn(a, ma), 6) >= need {
			pick.set[0], pick.mask[0] = a, ma
			return true, pick
		}
	}
	for a, ma := range masks {
		if bits.OnesCount16(ma) < 4 {
			continue
		}
		for sub := ma; sub > 0; sub = (sub - 1) & ma {
			if bits.OnesCount16(sub) != 4 {
				continue
			}
			for b, mb := range masks {
				if b != a && bits.OnesCount16(mb&^sub) >= 2 && ch.realIn(a, sub)+ch.realIn(b, mb&^sub) >= need {
					pick.set, pick.mask = [2]int{a, b}, [2]uint16{sub, mb &^ sub}
					return true, pick
				}
			}
		}
	}
	return false, pick
}

func (ch *gradChar) done() (bool, setPick) {
	w := ch.w
	switch w.tg.Kind {
	case TargetSlot:
		return !math.IsInf(ch.gradeAt[w.target], 1), setPick{}
	case TargetSet:
		return ch.setOK(w.bd.SetRule)
	}
	if w.minCount > 0 && ch.gradeCount() < w.minCount {
		return false, setPick{}
	}
	return ch.setOK(w.bd.SetRule)
}

// simulate plays one character until the target holds or the cap passes.
func (w *gradWorld) simulate(r *rng.Source) charResult {
	class, _ := r.WeightedPick(w.classW)
	ch := w.newChar(int8(class))
	trader := w.sc.TradeBPS > 0 && r.Uint64N(10_000) < uint64(w.sc.TradeBPS)
	total := w.ownRate
	if trader {
		total += w.mktRate
	}
	if res, ok := w.teach(ch); ok {
		return res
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
			return charResult{items: inf, class: ch.class, unique: ch.unique, spend: ch.spend, tax: ch.tax}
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
			return charResult{items: inf, class: ch.class, unique: ch.unique, spend: ch.spend, tax: ch.tax}
		}
		for _, o := range got {
			if !ch.accept(o, t, src) {
				continue
			}
			if ok, pick := ch.done(); ok {
				return ch.result(t, o.slot, pick)
			}
		}
	}
}

func (ch *gradChar) accept(o gradOutcome, t float64, src srcKind) bool {
	if !ch.offer(o, t, src) {
		return false
	}
	if src == srcTrade {
		ch.spend += ch.w.price[o.grade]
		ch.tax += ch.w.tax[o.grade]
	}
	return true
}

// teach gives the first realm's teaching items when the band counts them.
func (w *gradWorld) teach(ch *gradChar) (charResult, bool) {
	if w.tg.Kind != TargetFull || !w.bd.TeachingCounts || w.need < 0 || len(w.in.Econ.Realms) == 0 || w.in.Econ.Realms[0].Realm != w.tg.Realm {
		return charResult{}, false
	}
	for _, id := range TeachingSlots {
		s := int8(slices.IndexFunc(w.p.Slots, func(x loot.SlotWeight) bool { return x.Slot == id }))
		if s < 0 {
			continue
		}
		o := gradOutcome{slot: s, class: -1, grade: w.need, set: -1, unique: -1}
		if s == w.weapon {
			o.class = ch.class
		}
		ch.offer(o, 0, srcTeaching)
	}
	if ok, pick := ch.done(); ok {
		return ch.result(0, -1, pick), true
	}
	return charResult{}, false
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

// result records the counted items: the set slots that satisfy the set
// rule, then the earliest grade slots up to the band's count.
func (ch *gradChar) result(t float64, last int8, pick setPick) charResult {
	res := charResult{items: t, class: ch.class, last: last, unique: ch.unique, spend: ch.spend, tax: ch.tax, counted: true}
	for i := range res.slotAt {
		res.slotAt[i] = inf
	}
	var used uint16
	for k := range 2 {
		if pick.set[k] < 0 {
			continue
		}
		for s := range ch.w.p.Slots {
			if pick.mask[k]&(1<<s) == 0 {
				continue
			}
			at, src := ch.setAt[pick.set[k]][s], ch.setSrc[pick.set[k]][s]
			if ch.setMask[pick.set[k]]&(1<<s) == 0 {
				at, src = ch.eqAt[s], ch.eqSrc[s] // an equivalent piece stands in
			}
			res.slotAt[s] = at
			res.src[src]++
			used |= 1 << s
		}
	}
	ch.countGrades(&res, used)
	return res
}

func (ch *gradChar) countGrades(res *charResult, used uint16) {
	w := ch.w
	if w.need < 0 {
		return
	}
	var order []int
	for s := range w.p.Slots {
		if !math.IsInf(ch.gradeAt[s], 1) {
			order = append(order, s)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return ch.gradeAt[order[i]] < ch.gradeAt[order[j]] })
	n := bits.OnesCount16(used)
	for _, s := range order {
		if n >= max(w.minCount, 1) {
			break
		}
		if used&(1<<s) != 0 {
			continue
		}
		res.slotAt[s] = ch.gradeAt[s]
		res.src[ch.gradeSrc[s]]++
		n++
	}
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
		final[i] = math.Max(r.items, cr.EnhanceHours)
		byClass[r.class] = append(byClass[r.class], final[i])
		spend += float64(r.spend)
		tax += float64(r.tax)
		if !r.counted {
			continue
		}
		reached++
		hoursSum += final[i]
		if cr.EnhanceHours > r.items {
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
	if !math.IsInf(cr.Hours.P50, 1) && cr.Hours.P50 > 0 {
		cr.ShareSim = cr.EnhanceHours / cr.Hours.P50
	}
}
