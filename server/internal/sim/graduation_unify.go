package sim

import (
	"fmt"
	"hash/fnv"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item/band"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DEC-2026-099: one band judgement. shj-sim graduation (P0-D14) and
// graduation-conds both play characters on condWorld and judge them with
// band.Stock; graduation reads the full six-condition row (or the set
// condition for a TargetSet review run), graduation-conds every row.

// Enhancement share verdicts on max(simulated, target) P50 (DEC-2026-099 item 2, DEC-2026-102):
// a share outside 00 §9 item 4 is not tuned here but goes to a ruling.
const (
	shareVerdictWithin  = "within"
	shareVerdictPending = "待裁决"
)

// shareVerdict judges the simulated enhancement share against the red line.
func shareVerdict(c CycleResult) string {
	if c.ShareSimWithin {
		return shareVerdictWithin
	}
	return shareVerdictPending
}

func numBPS(v int64) num.BPS { return num.BPS(v) }

// condOutcome is one character's run: the hour of every condition set and,
// for graduation, what the report keeps of it.
type condOutcome struct {
	times condTimes
	res   charResult
}

// simulate plays one character's equipment until the stop mask holds or
// the cap passes, then (full targets) its souls.
func (cw *condWorld) simulate(r *rng.Source) condOutcome {
	class, _ := r.WeightedPick(cw.classW)
	ch := cw.newCondChar(int8(class))
	gc := &gradChar{w: cw.gradWorld, class: int8(class)}
	trader := cw.sc.TradeBPS > 0 && r.Uint64N(10_000) < uint64(cw.sc.TradeBPS)
	total := cw.ownRate
	if trader {
		total += cw.mktRate
	}
	cw.teach(ch, r)
	nextRaid, raidN := cw.raidAt(0), int64(0)
	t := 0.0
	var got []gradOutcome
	for math.IsInf(float64(ch.done[cw.stop]), 1) {
		dt := inf
		if total > 0 {
			dt = -math.Log(1-r.Float64()) / total
		}
		got = got[:0]
		src := srcRaid
		if nextRaid <= t+dt {
			t, raidN = nextRaid, raidN+1
			nextRaid = cw.raidAt(raidN)
			got = cw.raidDraws(r, got)
		} else {
			t += dt
			if o, s, hit := cw.streamDraw(r, gc, trader); hit {
				got, src = append(got, o), s
			}
		}
		if t > cw.capH {
			break
		}
		improved := false
		for _, o := range got {
			lv, q, eq := cw.rollItem(o, ch.class, r)
			improved = ch.offer(o, lv, q, eq, t, src) || improved
		}
		if improved {
			ch.check(t)
		}
	}
	soul := 0.0
	if cw.tg.Kind == TargetFull {
		soul = cw.souls.simulate(r, trader, cw.capH)
	}
	return condOutcome{times: condTimes{items: ch.done, soul: soul}, res: ch.result(soul)}
}

// offer keeps an item and its unique, paying for a market item that
// improved the character.
func (ch *condChar) offer(o gradOutcome, lv, q int8, eq bool, t float64, src srcKind) bool {
	cw := ch.cw
	improved := ch.keep(o, lv, q, eq, t, src)
	if o.unique >= 0 && cw.usableUni[ch.class][o.unique] && math.IsInf(ch.unique, 1) {
		ch.unique, improved = t, true
	}
	if improved && src == srcTrade {
		ch.spend += cw.price[o.grade]
		ch.tax += cw.tax[o.grade]
	}
	return improved
}

// teach gives the first realm's teaching items when the band counts them
// (23 §3 G1: 教学装计入; §7.3). They roll aptitude and affixes like a drop
// of their grade.
func (cw *condWorld) teach(ch *condChar, r *rng.Source) {
	if cw.tg.Kind != TargetFull || !cw.bd.TeachingCounts || cw.need < 0 || len(cw.in.Econ.Realms) == 0 || cw.in.Econ.Realms[0].Realm != cw.tg.Realm {
		return
	}
	for _, id := range TeachingSlots {
		s := int8(slices.IndexFunc(cw.p.Slots, func(x loot.SlotWeight) bool { return x.Slot == id }))
		if s < 0 {
			continue
		}
		o := gradOutcome{slot: s, class: -1, grade: cw.need, set: -1, unique: -1}
		if s == cw.weapon {
			o.class = ch.class
		}
		lv, q, eq := cw.rollItem(o, ch.class, r)
		ch.keep(o, lv, q, eq, 0, srcTeaching)
	}
	ch.check(0)
}

// result is what graduation keeps of a character: the items hour of the
// stop mask, the soul hour and the pieces of the judgement's assignment
// (their hours and sources; the last slot is the latest of them).
func (ch *condChar) result(soul float64) charResult {
	res := charResult{items: float64(ch.done[ch.cw.stop]), soul: soul, class: ch.class, last: -1, unique: ch.unique, spend: ch.spend, tax: ch.tax}
	for i := range res.slotAt {
		res.slotAt[i] = inf
	}
	if math.IsInf(res.items, 1) {
		return res
	}
	refs, ok := ch.stock.Assign(ch.cw.req, band.Conds(ch.cw.stop))
	if !ok {
		return res
	}
	res.counted = true
	last := -1.0
	for s, ref := range refs {
		if ref < 0 {
			continue
		}
		it := ch.log[ref]
		res.slotAt[s] = it.t
		res.src[it.src]++
		if it.t > last {
			last, res.last = it.t, int8(s)
		}
	}
	return res
}

// run plays n characters in parallel on one random stream key.
func (cw *condWorld) run() []condOutcome {
	n := cw.ci.Grad.Characters
	if n <= 0 {
		n = DefaultGradCharacters
	}
	out := make([]condOutcome, n)
	key := condKey(cw.ci, cw.sc, cw.tg)
	workers := min(int64(runtime.GOMAXPROCS(0)), n)
	var wg sync.WaitGroup
	for k := range workers {
		wg.Add(1)
		go func(k int64) {
			defer wg.Done()
			for c := k; c < n; c += workers {
				out[c] = cw.simulate(rng.NewGen(cw.ci.Grad.Seed*1_000_003+uint64(c)+1, key))
			}
		}(k)
	}
	wg.Wait()
	return out
}

func condKey(ci CondInput, sc GradScenario, tg GradTarget) uint64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "cond|%+v|%+v|%v", sc, tg, ci.Reforge)
	return h.Sum64()
}

// CondCyclesTarget runs every condition set of one graduation target.
func CondCyclesTarget(ci CondInput, sc GradScenario, tg GradTarget) (CondResult, error) {
	cw, err := newCondWorld(ci, sc, tg)
	if err != nil {
		return CondResult{}, err
	}
	out := cw.run()
	times := make([]condTimes, len(out))
	for i, o := range out {
		times[i] = o.times
	}
	return cw.aggregate(times), nil
}

// CondCycles runs every condition set of a band at its judge realm.
func CondCycles(ci CondInput, sc GradScenario, b build.Band) (CondResult, error) {
	tg, err := ci.Grad.bandTarget(b)
	if err != nil {
		return CondResult{}, err
	}
	return CondCyclesTarget(ci, sc, tg)
}

// runBandTarget is graduation's run of a full or set target.
func runBandTarget(in GraduationInput, sc GradScenario, tg GradTarget) (CycleResult, error) {
	cw, err := newCondWorld(CondInput{Grad: in}, sc, tg)
	if err != nil {
		return CycleResult{}, err
	}
	out := cw.run()
	res := make([]charResult, len(out))
	for i, o := range out {
		res[i] = o.res
	}
	return cw.gradWorld.aggregate(res)
}

// newCondWorldBand is the condition world of a band at its judge realm.
func newCondWorldBand(ci CondInput, sc GradScenario, b build.Band) (*condWorld, error) {
	tg, err := ci.Grad.bandTarget(b)
	if err != nil {
		return nil, err
	}
	return newCondWorld(ci, sc, tg)
}
