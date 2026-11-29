package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item/band"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// condWorld is the graduation world of one target: every equipment draw is
// kept, rolled for aptitude and qualified affixes, and judged by the one
// band judgement, band.Stock (DEC-2026-099). Both shj-sim graduation
// (P0-D14) and graduation-conds run on it.
type condWorld struct {
	*gradWorld
	ci       CondInput
	cb       condBand
	aptCum   []float64 // P(level ≥ i+1)
	req      band.Requirement
	lay      band.Layout
	gradeIdx int8             // grade the grade condition counts (−1 none)
	baoIdx   int8             // set minimum grade: equivalent pieces and the supply table
	slotSets [maxSlots]uint16 // sets whose member slots include a slot
	enhance  float64          // enhancement hours at F_G
	souls    soulWorld        // the soul condition's sources
	stop     CondMask         // equipment mask that ends a character's run
	stopOnly bool             // graduation: only the stop mask's hour is read (P1-D21)
}

// bandTarget is a band's full target at its judge realm.
func (in GraduationInput) bandTarget(b build.Band) (GradTarget, error) {
	bd, err := in.band(b)
	if err != nil {
		return GradTarget{}, err
	}
	return GradTarget{Band: b, Realm: bd.JudgeRealm, Kind: TargetFull}, nil
}

func newCondWorld(ci CondInput, sc GradScenario, tg GradTarget) (*condWorld, error) {
	if tg.Kind == TargetSlot {
		return nil, fmt.Errorf("sim: slot target %s is not a band judgement", tg.name())
	}
	bd, err := ci.Grad.band(tg.Band)
	if err != nil {
		return nil, err
	}
	gw, err := newGradWorldOpt(ci.Grad, sc, tg, true)
	if err != nil {
		return nil, err
	}
	cb, ok := ci.Grad.Cond.Bands[tg.Band]
	if !ok {
		return nil, fmt.Errorf("sim: no condition data for %s", tg.Band)
	}
	if cb, err = stageSouls(ci.Grad, cb, tg.Realm); err != nil {
		return nil, err
	}
	if len(gw.p.Sets) > band.MaxSets {
		return nil, fmt.Errorf("sim: %d sets, at most %d", len(gw.p.Sets), band.MaxSets)
	}
	cw := &condWorld{gradWorld: gw, ci: ci, cb: cb, gradeIdx: -1, baoIdx: int8(slices.Index(gw.p.Grades, gw.p.Replace.MinGrade)),
		enhance: float64(gw.enh.mats) / gw.flow, stop: condItemMasks - 1}
	if tg.Kind == TargetSet {
		cw.stop, cw.enhance = CondSet, 0
	}
	if bd.MinGradeCount > 0 {
		cw.gradeIdx = int8(slices.Index(gw.p.Grades, bd.MinGrade))
	}
	cw.setLevels()
	cw.setRequirement(bd)
	if err := cw.req.Validate(cw.lay); err != nil {
		return nil, fmt.Errorf("sim: %s: %w", tg.name(), err)
	}
	cw.souls, err = newSoulWorld(gw, cb)
	return cw, err
}

// stageSouls sets the souls beside the natal one a band asks at realm,
// through the band judgement's staging (DEC-2026-100).
func stageSouls(in GraduationInput, cb condBand, realm build.RealmID) (condBand, error) {
	order := make([]build.RealmID, 0, len(in.Econ.Realms))
	for _, r := range in.Econ.Realms {
		order = append(order, r.Realm)
	}
	if err := band.ValidateStages(order, cb.SoulStages); err != nil {
		return cb, fmt.Errorf("sim: build_band: %w", err)
	}
	cb.SoulOthers = max(band.StagedSouls(order, cb.SoulCount, cb.SoulStages, realm)-1, 0)
	return cb, nil
}

// setLevels turns the band's aptitude floors into levels: key slots need
// KeyApt, the others OtherApt (0 = none).
func (cw *condWorld) setLevels() {
	floors := band.AptitudeFloors(numBPS(cw.cb.OtherApt), numBPS(cw.cb.KeyApt))
	for _, t := range floors {
		cw.aptCum = append(cw.aptCum, cw.ci.Grad.Cond.aptShare(int64(t)))
	}
	for si, s := range cw.p.Slots {
		if slices.Contains(cw.cb.KeySlots, s.Slot) {
			cw.req.Level[si] = band.FloorLevel(floors, numBPS(cw.cb.KeyApt))
		} else if cw.cb.OtherApt > 0 {
			cw.req.Level[si] = band.FloorLevel(floors, numBPS(cw.cb.OtherApt))
		}
	}
}

// setRequirement fills the band's requirement and the stock layout.
func (cw *condWorld) setRequirement(bd bind.GraduationBand) {
	switch bd.SetRule {
	case bind.SetRuleFour:
		cw.req.Combos = []band.SetCombo{{4}}
	case bind.SetRuleSixOrMixed:
		cw.req.Combos = []band.SetCombo{{6}, {4, 2}}
	}
	cw.req.MinReal, cw.req.Grades, cw.req.Qualified = bd.MinTrueSet, bd.MinGradeCount, cw.cb.Affixes
	cw.lay = band.Layout{Slots: len(cw.p.Slots), Levels: len(cw.aptCum), Filler: true}
	for si, s := range cw.p.Sets {
		var m uint16
		for _, slot := range s.Slots {
			if i := slices.IndexFunc(cw.p.Slots, func(x loot.SlotWeight) bool { return x.Slot == slot }); i >= 0 {
				m |= 1 << i
				cw.slotSets[i] |= 1 << si
			}
		}
		cw.lay.Sets = append(cw.lay.Sets, band.SetShape{Members: m})
	}
}

// rollItem draws an item's aptitude level and qualified affix count, and
// whether a loose piece is an equivalent piece (DEC-2026-093: grade at
// least the sets' minimum, aptitude at least the reserve-adjusted standard).
func (cw *condWorld) rollItem(o gradOutcome, class int8, r *rng.Source) (int8, int8, bool) {
	u := r.Float64()
	eq := o.set < 0 && o.grade >= cw.baoIdx && u < cw.ci.Grad.Cond.EquivShare
	lv := int8(0)
	for i, p := range cw.aptCum {
		if u < p {
			lv = int8(i + 1)
		}
	}
	k, _ := r.WeightedPick(cw.ci.Grad.Cond.AffixCount[o.grade])
	sq := cw.ci.Grad.Cond.Qual[class][o.slot]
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

// condItem is a kept item: its hour, source and slot.
type condItem struct {
	t    float64
	src  srcKind
	slot int8
}

// condChar is one character's stock and the hour each equipment mask held.
type condChar struct {
	cw     *condWorld
	class  int8
	stock  *band.Stock
	log    []condItem
	done   [condItemMasks]float32
	left   int
	unique float64
	spend  int64
	tax    int64
	got    []gradOutcome // the draws of one event (scratch)
}

func (cw *condWorld) newCondChar(class int8) *condChar {
	st, err := band.NewStock(cw.lay)
	if err != nil {
		panic(err) // the layout was checked by newCondWorld
	}
	ch := &condChar{stock: st}
	cw.resetCondChar(ch, class)
	return ch
}

// resetCondChar makes ch a new character of class, keeping its stock and
// slices' memory (P1-D21: a worker reuses one character).
func (cw *condWorld) resetCondChar(ch *condChar, class int8) {
	ch.stock.Reset()
	*ch = condChar{cw: cw, class: class, stock: ch.stock, log: ch.log[:0], got: ch.got[:0], left: condItemMasks - 1, unique: inf}
	for m := range ch.done {
		ch.done[m] = float32(inf)
	}
	ch.done[0] = 0
}

// add keeps an item at hour 0 from the field (tests).
func (ch *condChar) add(o gradOutcome, lv, q int8, eq bool) bool {
	return ch.keep(o, lv, q, eq, 0, srcField)
}

// keep puts an item in the stock; it reports whether the stock improved.
// A set piece meets every aptitude level: set pieces are not held to the
// aptitude floors (DEC-2026-093).
func (ch *condChar) keep(o gradOutcome, lv, q int8, eq bool, t float64, src srcKind) bool {
	cw := ch.cw
	if o.slot == cw.weapon && o.class != ch.class {
		return false
	}
	it := band.Item{Slot: int(o.slot), Level: int(lv), Set: -1, Grade: cw.gradeIdx >= 0 && o.grade >= cw.gradeIdx,
		Qualified: int(q), Top: ^uint16(0), Ref: int32(len(ch.log))}
	if o.set >= 0 {
		it.Level = len(cw.aptCum)
		if cw.usableSet[ch.class][o.set] {
			it.Set = int(o.set)
		}
	}
	if eq {
		it.Equiv = cw.slotSets[o.slot]
	}
	if !ch.stock.Add(it) {
		return false
	}
	ch.log = append(ch.log, condItem{t: t, src: src, slot: o.slot})
	return true
}

// feasible asks the band judgement about an equipment mask: the first four
// CondMask bits are band.Conds' bits.
func (ch *condChar) feasible(m CondMask) bool {
	return ch.stock.Feasible(ch.cw.req, band.Conds(m&(condItemMasks-1)))
}

// check records every open equipment mask that now holds. Dropping a
// condition only relaxes the judgement, so a mask with an open (now
// failing) sub-mask fails too and is not asked (P1-D21); masks go in
// ascending order, so every sub-mask is settled first. Graduation
// (stopOnly) asks only the single conditions inside the stop mask and the
// stop mask itself. The reference path (refJudge) asks every open mask.
func (ch *condChar) check(t float64) {
	cw := ch.cw
	for m := CondMask(1); m < condItemMasks; m++ {
		if !ch.open(m) || (!cw.ci.Grad.refJudge && ch.skip(m)) {
			continue
		}
		if ch.feasible(m) {
			ch.done[m] = float32(t)
			ch.left--
		}
	}
}

func (ch *condChar) open(m CondMask) bool { return math.IsInf(float64(ch.done[m]), 1) }

// skip reports whether mask m need not be judged now: graduation does not
// read it, or a judged sub-mask of it fails.
func (ch *condChar) skip(m CondMask) bool {
	single := m&(m-1) == 0
	if !ch.cw.stopOnly {
		for b := m; b != 0; b &= b - 1 {
			if sub := m &^ (b & -b); sub != 0 && ch.open(sub) {
				return true
			}
		}
		return false
	}
	if m != ch.cw.stop {
		return !single || m&ch.cw.stop == 0
	}
	for b := m; b != 0 && !single; b &= b - 1 {
		if ch.open(b & -b) {
			return true
		}
	}
	return false
}
