package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// srcKind is where a counted item came from.
type srcKind int8

const (
	srcField srcKind = iota
	srcElite
	srcCave
	srcRegion
	srcRaid
	srcTrade
	srcTeaching
	nSrc
)

var srcNames = [nSrc]string{"field", "elite", "cave", "region_boss", "raid_boss", "trade", "teaching"}

// SourceOrder lists the source names in report order.
func SourceOrder() []string { return srcNames[:] }

// SourceCategories maps sources to the path rows of 23 §7.4.
var SourceCategories = [nSrc]string{"普通/稀有野外", "洞天/精英/妖王", "洞天/精英/妖王", "洞天/精英/妖王", "团队首领/世界事件", "交易与打造补位", "主线教学装"}

const maxSlots = 16

// gradSource is a Poisson stream of relevant equipment draws.
type gradSource struct {
	kind srcKind
	rate float64 // relevant draws per effective hour
	tab  outcomeTable
	sets []int
}

// raidOption is one team-boss kill: per roll, a relevant draw arrives with
// probability chance ÷ players × relevant share.
type raidOption struct {
	tab   outcomeTable
	sets  []int
	rolls int
	draw  float64
}

// gradWorld holds the constants of one scenario and target.
type gradWorld struct {
	in        GraduationInput
	sc        GradScenario
	tg        GradTarget
	bd        bind.GraduationBand
	p         loot.Params
	own       []gradSource
	market    []gradSource
	ownRate   float64
	mktRate   float64
	raids     []raidOption
	raidWeek  int64
	weekHours float64
	need      int8 // grade index a grade slot needs; -1 none
	minCount  int
	target    int8 // TargetSlot slot index
	weapon    int8
	usableSet [][]bool // by class
	usableUni [][]bool
	classW    []uint64
	classQ    []float64 // market relabel probability per buyer class
	capH      float64
	price     []int64
	tax       []int64
	enh       enhancement
	flow      float64
	cons      float64
	t50, t90  float64
	keepAll   bool     // condition analysis: every equipment draw is relevant
	setSlots  []uint16 // member slots per set
	setGrade  int8     // minimum grade of a set piece, hence of an equivalent piece
}

func newGradWorld(in GraduationInput, sc GradScenario, tg GradTarget) (*gradWorld, error) {
	return newGradWorldOpt(in, sc, tg, false)
}

// newGradWorldOpt is newGradWorld; keepAll makes every equipment draw
// relevant (the condition analysis rolls aptitude and affixes itself).
func newGradWorldOpt(in GraduationInput, sc GradScenario, tg GradTarget, keepAll bool) (*gradWorld, error) {
	bd, err := in.band(tg.Band)
	if err != nil {
		return nil, err
	}
	w := &gradWorld{in: in, sc: sc, tg: tg, bd: bd, p: in.Loot, need: -1, target: -1, keepAll: keepAll}
	if sc.SetChanceBPS > 0 {
		w.p.Replace.SetChance = num.BPS(sc.SetChanceBPS)
	}
	if len(w.p.Slots) > maxSlots {
		return nil, fmt.Errorf("%d slots, at most %d", len(w.p.Slots), maxSlots)
	}
	w.weapon = int8(slices.IndexFunc(w.p.Slots, func(s loot.SlotWeight) bool { return s.Slot == w.p.WeaponSlot }))
	if err := w.setTargets(); err != nil {
		return nil, err
	}
	if w.t50, w.t90, err = targetHours(in.Econ, tg); err != nil {
		return nil, err
	}
	w.capH = gradCapFactor * w.t50
	if w.enh, err = bandEnhancement(in, tg, bd); err != nil {
		return nil, err
	}
	if w.flow, w.cons, err = forgeFlow(in.Econ); err != nil {
		return nil, err
	}
	w.setClasses()
	w.setEquivalence()
	if err := w.setPrices(); err != nil {
		return nil, err
	}
	return w, w.buildSources()
}

func (w *gradWorld) setTargets() error {
	switch w.tg.Kind {
	case TargetSlot:
		w.target = int8(slices.IndexFunc(w.p.Slots, func(s loot.SlotWeight) bool { return s.Slot == w.tg.Slot }))
		if w.target < 0 {
			return fmt.Errorf("unknown slot %q", w.tg.Slot)
		}
		w.need, w.minCount = 0, 1
	case TargetFull:
		if w.bd.MinGradeCount > 0 {
			w.need, w.minCount = int8(slices.Index(w.p.Grades, w.bd.MinGrade)), w.bd.MinGradeCount
			if w.need < 0 {
				return fmt.Errorf("unknown grade %q", w.bd.MinGrade)
			}
		}
	}
	return nil
}

func (w *gradWorld) setClasses() {
	n := len(w.p.Classes)
	w.classW = make([]uint64, n)
	for i := range w.classW {
		w.classW[i] = 1
		if i < len(w.sc.ClassWeights) {
			w.classW[i] = uint64(w.sc.ClassWeights[i])
		}
	}
	total := float64(sumU(w.classW))
	for i := range n {
		share := float64(w.classW[i]) / total
		w.classQ = append(w.classQ, math.Min(1, (1-share)/(float64(n)*share)))
		var us, uu []bool
		for _, s := range w.p.Sets {
			us = append(us, s.Class == "" || s.Class == w.p.Classes[i])
		}
		for _, u := range w.p.Uniques {
			uu = append(uu, u.Class == "" || u.Class == w.p.Classes[i])
		}
		w.usableSet, w.usableUni = append(w.usableSet, us), append(w.usableUni, uu)
	}
}

// setPrices values a market purchase at the system minimum valuation of its
// grade and realm and its trade tax (11 §7.4, §7.6).
func (w *gradWorld) setPrices() error {
	for _, g := range w.p.Grades {
		v, err := econ.SystemMinValuation(w.in.Econ, econ.Asset{Type: econ.AssetEquipment, Grade: g, Realm: w.tg.Realm, Qty: 1})
		if err != nil {
			return err
		}
		var tax int64
		if v.Value > 0 {
			if tax, err = econ.TradeTax(w.in.Econ, v.Value, econ.OutcomeFilled); err != nil {
				return err
			}
		}
		w.price, w.tax = append(w.price, v.Value), append(w.tax, tax)
	}
	return nil
}

// setEquivalence fills the set member slots and the equivalent-piece grade
// (DEC-2026-093). The model has no aptitude: an equivalent piece needs
// R ≥ 1.00 × (1 − 20% reserve) = 0.80, below the lowest natural aptitude
// (07 §5: 0.90), so every loose piece of the grade qualifies; the
// condition analysis rolls the threshold (CondInput.EquivShare).
func (w *gradWorld) setEquivalence() {
	w.setGrade = int8(slices.Index(w.p.Grades, w.p.Replace.MinGrade))
	for _, s := range w.p.Sets {
		var m uint16
		for _, slot := range s.Slots {
			if i := slices.IndexFunc(w.p.Slots, func(x loot.SlotWeight) bool { return x.Slot == slot }); i >= 0 {
				m |= 1 << i
			}
		}
		w.setSlots = append(w.setSlots, m)
	}
}

// equivalent reports whether a draw is an equivalent loose piece: no set,
// grade at least the set minimum (a lower grade has no same-grade set piece).
func (w *gradWorld) equivalent(o gradOutcome) bool {
	return w.setGrade >= 0 && o.set < 0 && o.grade >= w.setGrade
}

// keep is the relevance filter of the target's draws.
func (w *gradWorld) keep(o gradOutcome) bool {
	switch {
	case w.keepAll:
		return true
	case w.tg.Kind == TargetSlot:
		return o.slot == w.target
	case w.tg.Kind == TargetSet:
		return o.set >= 0 || w.equivalent(o)
	}
	return (w.need >= 0 && o.grade >= w.need) || (w.bd.SetRule != bind.SetRuleNone && (o.set >= 0 || w.equivalent(o))) || (w.tg.Band == build.BandG3 && o.unique >= 0)
}

var tierKinds = map[loot.Tier]srcKind{"NORMAL": srcField, "RARE": srcField, "ELITE": srcElite, "CAVE_BOSS": srcCave, "REGION_BOSS": srcRegion, "RAID_BOSS": srcRaid}

// killRate is kills per effective hour of a tier under the scenario.
func (w *gradWorld) killRate(t loot.Tier) float64 {
	sc := w.sc
	switch t {
	case "NORMAL":
		return float64(w.in.Econ.Cycle.KillsPerHour)
	case "ELITE":
		return float64(sc.ElitePerKiloHour) / 1000
	case "CAVE_BOSS":
		return float64(sc.CavePerKiloHour) / 1000
	case "REGION_BOSS":
		if sc.Party != PartySolo {
			return float64(sc.RegionPerKiloHour) / 1000
		}
	}
	return 0
}

func (w *gradWorld) buildSources() error {
	rr, err := econRealm(w.in.Econ, w.tg.Realm)
	if err != nil {
		return err
	}
	autoShare := bpsF(w.sc.AutoShareBPS)
	autoDraw := w.in.Realm.Cultivation.Auto.EquipDraw.Float64()
	for _, tier := range []loot.Tier{"NORMAL", "ELITE", "CAVE_BOSS", "REGION_BOSS"} {
		rate := w.killRate(tier)
		if rate == 0 || (w.sc.NormalOnly && tier != "NORMAL") {
			continue
		}
		ms := monstersIn(w.p, tier, rr)
		for _, m := range ms {
			nodes := nodesIn(m, rr)
			for _, node := range nodes {
				per := rate / float64(len(ms)) / float64(len(nodes))
				modes := []struct {
					auto bool
					f    float64
				}{{false, 1}}
				if tier == "NORMAL" || tier == "ELITE" {
					modes = []struct {
						auto bool
						f    float64
					}{{false, 1 - autoShare}, {true, autoShare * autoDraw}}
				}
				for _, md := range modes {
					if md.f <= 0 {
						continue
					}
					if err := w.addSource(m, node, md.auto, per*md.f); err != nil {
						return err
					}
				}
			}
		}
	}
	w.ownRate, w.mktRate = 0, 0
	fill := bpsF(w.sc.TradeBPS) * bpsF(w.sc.MarketFillBPS)
	for _, s := range w.own {
		w.ownRate += s.rate
		m := s
		m.rate *= fill
		w.market = append(w.market, m)
		w.mktRate += m.rate
	}
	return w.buildRaids(rr)
}

func (w *gradWorld) deathEvent(m loot.MonsterDef, node build.Node, auto bool) loot.DeathEvent {
	ev := loot.DeathEvent{MonsterID: m.ID, Tier: m.Tier, Node: node, Region: m.Region, MapID: m.MapID, CaveTier: m.CaveTier, Eligible: 1, AutoBattle: auto, FieldEvent: m.FieldEvent}
	if m.Tier == "CAVE_BOSS" && ev.CaveTier == "" {
		ev.CaveTier = GradCaveTier[w.tg.Band]
	}
	return ev
}

func (w *gradWorld) addSource(m loot.MonsterDef, node build.Node, auto bool, kills float64) error {
	ev := w.deathEvent(m, node, auto)
	tp, ok := tierProfile(w.p, m.Tier)
	if !ok {
		return fmt.Errorf("tier %s", m.Tier)
	}
	dist, err := outcomeDistribution(w.p, ev)
	if err != nil {
		return err
	}
	tab := newOutcomeTable(dist, w.keep)
	if tab.rel <= 0 {
		return nil
	}
	draws := kills * float64(tp.EquipRolls) * tp.EquipChance.Float64() / w.players(tp)
	w.own = append(w.own, gradSource{kind: tierKinds[m.Tier], rate: draws * tab.rel, tab: tab, sets: sourceSetIdx(w.p, ev)})
	return nil
}

func (w *gradWorld) players(tp loot.TierProfile) float64 {
	if !tp.SharedPool {
		return 1
	}
	return float64(max(w.in.Caps.Players[string(tp.Tier)], 1))
}

func (w *gradWorld) buildRaids(rr econ.RealmRow) error {
	if w.sc.Party == PartySolo || w.sc.NormalOnly {
		return nil
	}
	w.raidWeek = w.sc.RaidWeeklyCap
	if w.raidWeek < 0 {
		w.raidWeek = w.in.Caps.WeeklyTeamBoss
	}
	w.weekHours = 7 * float64(w.sc.DailyMilliHours) / 1000
	for _, m := range monstersIn(w.p, "RAID_BOSS", rr) {
		tp, ok := tierProfile(w.p, m.Tier)
		if !ok {
			return fmt.Errorf("tier %s", m.Tier)
		}
		for _, node := range nodesIn(m, rr) {
			ev := w.deathEvent(m, node, false)
			dist, err := outcomeDistribution(w.p, ev)
			if err != nil {
				return err
			}
			tab := newOutcomeTable(dist, w.keep)
			w.raids = append(w.raids, raidOption{tab: tab, sets: sourceSetIdx(w.p, ev), rolls: tp.EquipRolls, draw: tp.EquipChance.Float64() / w.players(tp)})
		}
	}
	if len(w.raids) == 0 || w.weekHours <= 0 {
		w.raidWeek = 0
	}
	return nil
}

// monstersIn lists the monsters of a tier whose nodes overlap the realm.
func monstersIn(p loot.Params, tier loot.Tier, rr econ.RealmRow) []loot.MonsterDef {
	var out []loot.MonsterDef
	for _, m := range p.Monsters {
		if m.Tier == tier && m.NodeMax >= rr.FirstNode && m.NodeMin <= rr.LastNode {
			out = append(out, m)
		}
	}
	return out
}

func nodesIn(m loot.MonsterDef, rr econ.RealmRow) []build.Node {
	var out []build.Node
	for n := max(m.NodeMin, rr.FirstNode); n <= min(m.NodeMax, rr.LastNode); n++ {
		out = append(out, n)
	}
	return out
}

// relabel turns a market candidate into what a buyer of class b can find:
// class-bound items (weapons, class sets) are offered to b at the rate
// other classes' players sell them, (1 − w_b) ÷ (C × w_b) of the draws,
// and only as items the source can yield for b.
func (w *gradWorld) relabel(o gradOutcome, sets []int, b int8, r *rng.Source) (gradOutcome, bool) {
	classSet := o.set >= 0 && w.p.Sets[o.set].Class != ""
	if o.slot != w.weapon && !classSet {
		return o, true
	}
	if r.Float64() >= w.classQ[b] {
		return o, false
	}
	if o.slot == w.weapon {
		o.class, o.unique = b, -1
	}
	if classSet {
		o.set = w.classSetFor(sets, o.slot, b)
		if o.set < 0 && o.slot != w.weapon {
			return o, false
		}
	}
	return o, true
}

func (w *gradWorld) classSetFor(sets []int, slot, b int8) int8 {
	for _, si := range sets {
		s := w.p.Sets[si]
		if s.Class == w.p.Classes[b] && slices.Contains(s.Slots, w.p.Slots[slot].Slot) {
			return int8(si)
		}
	}
	return -1
}
