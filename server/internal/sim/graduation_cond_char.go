package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

const (
	condSetKeys = 16 // sets + "no set"
	condLevels  = 3  // aptitude levels: any, ≥ lower threshold, ≥ upper
	condStates  = 256
)

// condWorld is a graduation world whose every equipment draw is kept,
// plus the per-item aptitude and affix rolls and the band's conditions.
type condWorld struct {
	*gradWorld
	ci       CondInput
	cb       condBand
	aptCum   []float64      // P(level ≥ i+1)
	req      [maxSlots]int8 // aptitude level a slot needs
	baoIdx   int8           // first grade counted by the grade condition
	needs    [][2]int       // set options: pieces of set A, of set B
	setSlots []int          // slots per set
	gNeed    int            // grade-count condition
	tNeed    int            // real set pieces among the counted (DEC-2026-095)
	enhance  float64        // enhancement hours at F_G
	souls    soulWorld      // the soul condition's sources
	cnt      [][]uint64     // affix count weights by grade
	qual     [][]slotQual   // by class, slot
	setMask  []uint16       // member slots per set
}

func newCondWorld(ci CondInput, sc GradScenario, b build.Band) (*condWorld, error) {
	bd, err := ci.Grad.band(b)
	if err != nil {
		return nil, err
	}
	gw, err := newGradWorldOpt(ci.Grad, sc, GradTarget{Band: b, Realm: bd.JudgeRealm, Kind: TargetFull}, true)
	if err != nil {
		return nil, err
	}
	cb, ok := ci.Bands[b]
	if !ok {
		return nil, fmt.Errorf("sim: no condition data for %s", b)
	}
	if len(gw.p.Sets)+1 > condSetKeys {
		return nil, fmt.Errorf("sim: %d sets, at most %d", len(gw.p.Sets), condSetKeys-1)
	}
	cw := &condWorld{gradWorld: gw, ci: ci, cb: cb, cnt: ci.AffixCount, qual: ci.Qual,
		baoIdx: int8(slices.Index(gw.p.Grades, gw.p.Replace.MinGrade)), gNeed: bd.MinGradeCount, tNeed: bd.MinTrueSet,
		enhance: float64(gw.enh.mats) / gw.flow}
	cw.setLevels()
	cw.setNeeds(bd.SetRule)
	for _, n := range cw.needs {
		if s := (n[0] + 1) * (n[1] + 1) * (cw.gNeed + 1) * (cw.tNeed + 1); s > condStates {
			return nil, fmt.Errorf("sim: %s condition needs %d states, at most %d", b, s, condStates)
		}
	}
	for _, s := range gw.p.Sets {
		var m uint16
		for _, slot := range s.Slots {
			if i := slices.IndexFunc(gw.p.Slots, func(x loot.SlotWeight) bool { return x.Slot == slot }); i >= 0 {
				m |= 1 << i
			}
		}
		cw.setMask = append(cw.setMask, m)
	}
	cw.souls, err = newSoulWorld(gw, cb)
	return cw, err
}

// setLevels turns the band's aptitude floors into levels: key slots need
// KeyApt, the others OtherApt (0 = none).
func (cw *condWorld) setLevels() {
	var thr []int64
	for _, t := range []int64{cw.cb.OtherApt, cw.cb.KeyApt} {
		if t > 0 && !slices.Contains(thr, t) {
			thr = append(thr, t)
		}
	}
	slices.Sort(thr)
	for _, t := range thr {
		cw.aptCum = append(cw.aptCum, cw.ci.aptShare(t))
	}
	level := func(t int64) int8 { return int8(slices.Index(thr, t) + 1) }
	for si, s := range cw.p.Slots {
		if slices.Contains(cw.cb.KeySlots, s.Slot) {
			cw.req[si] = level(cw.cb.KeyApt)
		} else if cw.cb.OtherApt > 0 {
			cw.req[si] = level(cw.cb.OtherApt)
		}
	}
}

func (cw *condWorld) setNeeds(rule bind.SetRule) {
	for _, s := range cw.p.Sets {
		cw.setSlots = append(cw.setSlots, len(s.Slots))
	}
	switch rule {
	case bind.SetRuleFour:
		cw.needs = [][2]int{{4, 0}}
	case bind.SetRuleSixOrMixed:
		cw.needs = [][2]int{{6, 0}, {4, 2}}
	}
}

// rollItem draws an item's aptitude level and qualified affix count, and
// whether a loose piece is an equivalent piece (DEC-2026-093: grade at
// least the sets' minimum, aptitude at least the reserve-adjusted standard).
func (cw *condWorld) rollItem(o gradOutcome, class int8, r *rng.Source) (int8, int8, bool) {
	u := r.Float64()
	eq := o.set < 0 && o.grade >= cw.baoIdx && u < cw.ci.EquivShare
	lv := int8(0)
	for i, p := range cw.aptCum {
		if u < p {
			lv = int8(i + 1)
		}
	}
	k, _ := r.WeightedPick(cw.cnt[o.grade])
	sq := cw.qual[class][o.slot]
	q, n, m := 0, sq.N, sq.M
	for range k {
		if n > 0 && r.IntN(n) < m {
			q, m = q+1, m-1
		}
		n--
	}
	if cw.ci.Reforge && k > q {
		p := float64(m) / float64(max(sq.N-k+1, 1))
		if r.Float64() < 1-math.Pow(1-p, 4) {
			q++
		}
	}
	return lv, int8(q), eq
}

// condChar is one character's best items per slot, aptitude level, set
// key (set index + 1, 0 none) and grade flag: the most qualified affixes.
type condChar struct {
	cw    *condWorld
	class int8
	best  [maxSlots][condLevels][condSetKeys][2]int8
	any   [maxSlots][condLevels][2]int8
	eq    [maxSlots][condLevels]int8 // equivalent loose pieces (bao or better)
	done  [condItemMasks]float32
	left  int
}

func (cw *condWorld) newCondChar(class int8) *condChar {
	ch := &condChar{cw: cw, class: class, left: condItemMasks - 1}
	for s := range ch.best {
		for l := range ch.best[s] {
			for k := range ch.best[s][l] {
				ch.best[s][l][k] = [2]int8{-1, -1}
			}
			ch.any[s][l] = [2]int8{-1, -1}
			ch.eq[s][l] = -1
		}
	}
	for m := range ch.done {
		ch.done[m] = float32(inf)
	}
	ch.done[0] = 0
	return ch
}

// add keeps an item; it reports whether any slot table improved. A set
// piece meets every aptitude level: set pieces are not held to the
// aptitude floors (DEC-2026-093).
func (ch *condChar) add(o gradOutcome, lv, q int8, eq bool) bool {
	if o.slot == ch.cw.weapon && o.class != ch.class {
		return false
	}
	if o.set >= 0 {
		lv = int8(len(ch.cw.aptCum))
	}
	key := 0
	if o.set >= 0 && ch.cw.usableSet[ch.class][o.set] {
		key = int(o.set) + 1
	}
	g := 0
	if o.grade >= ch.cw.baoIdx {
		g = 1
	}
	improved := false
	for l := int8(0); l <= lv; l++ {
		if key > 0 && q > ch.best[o.slot][l][key][g] {
			ch.best[o.slot][l][key][g], improved = q, true
		}
		if q > ch.any[o.slot][l][g] {
			ch.any[o.slot][l][g], improved = q, true
		}
		if eq && q > ch.eq[o.slot][l] {
			ch.eq[o.slot][l], improved = q, true
		}
	}
	return improved
}

// check records every open equipment mask that now holds.
func (ch *condChar) check(t float64) {
	for m := CondMask(1); m < condItemMasks; m++ {
		if math.IsInf(float64(ch.done[m]), 1) && ch.feasible(m) {
			ch.done[m] = float32(t)
			ch.left--
		}
	}
}

// condNeed is one feasibility question.
type condNeed struct {
	lv           [maxSlots]int8
	a, b, na, nb int
	g, q, t      int // grade slots, qualified affixes, real set pieces
}

func (ch *condChar) feasible(m CondMask) bool {
	nd := condNeed{a: -1, b: -1}
	if m&CondApt != 0 {
		nd.lv = ch.cw.req
	}
	if m&CondGrade != 0 {
		nd.g = ch.cw.gNeed
	}
	if m&CondAffix != 0 {
		nd.q = ch.cw.cb.Affixes
	}
	if !ch.precheck(nd) {
		return false
	}
	if m&CondSet == 0 || len(ch.cw.needs) == 0 {
		return ch.dp(nd)
	}
	nd.t = ch.cw.tNeed
	return ch.feasibleSets(nd)
}

func (ch *condChar) feasibleSets(nd condNeed) bool {
	sets := ch.cw.usableSet[ch.class]
	for _, need := range ch.cw.needs {
		nd.na, nd.nb = need[0], need[1]
		for a := range sets {
			if !sets[a] || ch.cw.setSlots[a] < nd.na || ch.setCount(nd, a) < nd.na {
				continue
			}
			nd.a = a
			if nd.nb == 0 {
				if nd.b = -1; ch.dp(nd) {
					return true
				}
				continue
			}
			for b := range sets {
				if b != a && sets[b] && ch.setCount(nd, b) >= nd.nb {
					if nd.b = b; ch.dp(nd) {
						return true
					}
				}
			}
		}
	}
	return false
}

// setCount counts the slots that can hold a piece of set s or an
// equivalent piece standing in for one.
func (ch *condChar) setCount(nd condNeed, s int) int {
	n := 0
	for si := range ch.cw.p.Slots {
		if ch.best[si][nd.lv[si]][s+1][1] >= 0 || ch.best[si][nd.lv[si]][s+1][0] >= 0 || ch.eqQ(si, nd.lv[si], s) >= 0 {
			n++
		}
	}
	return n
}

// eqQ is the best equivalent piece of slot si standing in for set s (−1
// none): the slot must be one of the set's member slots.
func (ch *condChar) eqQ(si int, lv int8, s int) int8 {
	if ch.cw.setMask[s]&(1<<si) == 0 {
		return -1
	}
	return ch.eq[si][lv]
}

// freeQ is the best free choice of a slot for grade flag g (−1 none); a
// slot without an aptitude floor can always hold transition gear.
func (ch *condChar) freeQ(si int, lv int8, g int) int8 {
	q := ch.any[si][lv][g]
	if g == 0 && lv == 0 && q < 0 {
		return 0
	}
	return q
}

func (ch *condChar) precheck(nd condNeed) bool {
	grades, affix := 0, 0
	for si := range ch.cw.p.Slots {
		q0, q1 := ch.freeQ(si, nd.lv[si], 0), ch.freeQ(si, nd.lv[si], 1)
		if q0 < 0 && q1 < 0 {
			return false
		}
		if q1 >= 0 {
			grades++
		}
		affix += int(max(q0, q1))
	}
	return grades >= nd.g && affix >= nd.q
}

// dp assigns one item per slot: set A, set B or free, maximising qualified
// affixes over (pieces of A, pieces of B, grade slots, real set pieces),
// each capped at its need; an equivalent piece counts toward its set but
// not as a real piece (DEC-2026-095).
func (ch *condChar) dp(nd condNeed) bool {
	da, db, dg, dt := nd.na+1, nd.nb+1, nd.g+1, nd.t+1
	size := da * db * dg * dt
	var cur, nxt [condStates]int16
	for i := range size {
		cur[i] = -1
	}
	cur[0] = 0
	for si := range ch.cw.p.Slots {
		for i := range size {
			nxt[i] = -1
		}
		for i := range size {
			if cur[i] >= 0 {
				ch.dpStep(nd, si, i, cur[i], &nxt)
			}
		}
		cur = nxt
	}
	return cur[size-1] >= int16(nd.q)
}

// dpStep extends state i (value v) by every choice for slot si.
func (ch *condChar) dpStep(nd condNeed, si, i int, v int16, nxt *[condStates]int16) {
	db, dg, dt := nd.nb+1, nd.g+1, nd.t+1
	lv := nd.lv[si]
	ca, cb, cg, ct := i/(db*dg*dt), i/(dg*dt)%db, i/dt%dg, i%dt
	put := func(na, nb, g, t int, q int8) {
		if q < 0 {
			return
		}
		j := ((min(na, nd.na)*db+min(nb, nd.nb))*dg+min(cg+g, nd.g))*dt + min(t, nd.t)
		nxt[j] = max(nxt[j], v+int16(q))
	}
	for g := range 2 {
		put(ca, cb, g, ct, ch.freeQ(si, lv, g))
		if nd.a >= 0 {
			put(ca+1, cb, g, ct+1, ch.best[si][lv][nd.a+1][g])
		}
		if nd.b >= 0 {
			put(ca, cb+1, g, ct+1, ch.best[si][lv][nd.b+1][g])
		}
	}
	if nd.a >= 0 {
		put(ca+1, cb, 1, ct, ch.eqQ(si, lv, nd.a))
	}
	if nd.b >= 0 {
		put(ca, cb+1, 1, ct, ch.eqQ(si, lv, nd.b))
	}
}

// simulate plays one character's equipment and souls until every
// equipment mask holds or the cap passes.
func (cw *condWorld) simulate(r *rng.Source) condTimes {
	class, _ := r.WeightedPick(cw.classW)
	ch := cw.newCondChar(int8(class))
	gc := &gradChar{w: cw.gradWorld, class: int8(class)}
	trader := cw.sc.TradeBPS > 0 && r.Uint64N(10_000) < uint64(cw.sc.TradeBPS)
	total := cw.ownRate
	if trader {
		total += cw.mktRate
	}
	nextRaid, raidN := cw.raidAt(0), int64(0)
	t := 0.0
	var got []gradOutcome
	for ch.left > 0 {
		dt := inf
		if total > 0 {
			dt = -math.Log(1-r.Float64()) / total
		}
		got = got[:0]
		if nextRaid <= t+dt {
			t, raidN = nextRaid, raidN+1
			nextRaid = cw.raidAt(raidN)
			got = cw.raidDraws(r, got)
		} else {
			t += dt
			if o, _, hit := cw.streamDraw(r, gc, trader); hit {
				got = append(got, o)
			}
		}
		if t > cw.capH {
			break
		}
		improved := false
		for _, o := range got {
			lv, q, eq := cw.rollItem(o, ch.class, r)
			improved = ch.add(o, lv, q, eq) || improved
		}
		if improved {
			ch.check(t)
		}
	}
	return condTimes{items: ch.done, soul: float32(cw.souls.simulate(r, trader, cw.capH))}
}

// raidDraws is every equipment roll of one team-boss kill (raidDraw stops
// at the first relevant one, which only matters when every draw is kept).
func (cw *condWorld) raidDraws(r *rng.Source, out []gradOutcome) []gradOutcome {
	opt := cw.raids[r.IntN(len(cw.raids))]
	for range opt.rolls {
		if opt.tab.rel > 0 && r.Float64() < opt.draw*opt.tab.rel {
			out = append(out, opt.tab.pick(r.Float64()))
		}
	}
	return out
}
