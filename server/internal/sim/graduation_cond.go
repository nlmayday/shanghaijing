package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item/band"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The condition analysis (P0-D14 G2/G3 cycle analysis) splits a band's
// hard conditions (23 §3) and times each subset on the graduation model.
// It is an analysis tool: it reads the configuration and changes nothing.

// CondMask is a set of graduation conditions.
type CondMask uint8

// Conditions: legal set (with slots), grade count, key-slot aptitude,
// qualified affix count, enhancement, soul condition.
const (
	CondSet CondMask = 1 << iota
	CondGrade
	CondApt
	CondAffix
	CondEnhance
	CondSoul
	condMasks     = 64
	condItemMasks = 16 // the first four conditions depend on equipment
)

var condNames = []string{"set", "grade", "apt", "affix", "enhance", "soul"}

func (m CondMask) String() string {
	var s []string
	for i, n := range condNames {
		if m&(1<<i) != 0 {
			s = append(s, n)
		}
	}
	if len(s) == 0 {
		return "none"
	}
	return strings.Join(s, "+")
}

// aptBand is one natural aptitude band (07 §5): uniform in [Min, Max).
type aptBand struct{ Min, Max, Weight int64 }

// slotQual is a manual's qualified affix families m out of the slot's n
// legal families (07 §7.3; 23 qualified_affix_rule).
type slotQual struct{ M, N int }

// condBand is what build_band adds to bind.GraduationBand.
type condBand struct {
	KeySlots         []build.SlotID
	KeyApt, OtherApt int64
	Affixes          int
	SoulOthers       int // souls beside the natal one at the target realm (newCondWorld)
	SoulCount        int // build_band min_equipped_count, natal counted
	SoulStages       []band.SoulStage
	SoulBao          int // bao or better souls, natal counted
	SoulXian         int // wild xian or better souls
}

// CondData is the condition data of build_band and the item tables the
// six-condition judgement reads; NewGraduationInput loads it.
type CondData struct {
	Apt        []aptBand
	AffixCount [][]uint64   // by grade index: weights of 0, 1, 2, 3 affixes
	Qual       [][]slotQual // by class index, by slot index (first manual)
	Bands      map[build.Band]condBand
	// EquivShare is P(aptitude ≥ the equivalent-piece threshold): a loose
	// piece's natural budget scales with R, so it matches a same-grade
	// standard-aptitude set piece minus the set reserve when R ≥ 1.00 ×
	// (1 − reserve) (DEC-2026-093; 07 §6, §6.1, §9).
	EquivShare float64
	// SourceTargets are the 23 §7.4 path ranges (fractions) by band and
	// path_id, from source_contribution_target.
	SourceTargets map[build.Band]map[string][2]float64
}

// CondInput is the graduation input (with its condition data) of a
// condition analysis run.
type CondInput struct {
	Grad GraduationInput
	// Reforge lets every item turn one unqualified affix with its four
	// reforges (07 §13), ignoring sacrifices and cost: an upper bound.
	Reforge bool
}

// CondRow is one condition set's percentiles.
type CondRow struct {
	Mask    CondMask
	Hours   Pct
	Reached float64
}

// CondResult is every condition set of one band.
type CondResult struct {
	Band         build.Band
	EnhanceHours float64
	CapHours     float64
	Rows         []CondRow
}

// NewCondInput wraps a graduation input; it reads the condition data from
// the snapshot when the input has none.
func NewCondInput(gin GraduationInput, src bind.Source) (CondInput, error) {
	if gin.Cond.Bands == nil {
		cd, err := readCondData(gin.Loot, src)
		if err != nil {
			return CondInput{}, err
		}
		gin.Cond = cd
	}
	return CondInput{Grad: gin}, nil
}

// readCondData reads the condition data from the snapshot.
func readCondData(p loot.Params, src bind.Source) (CondData, error) {
	ci := CondData{Bands: map[build.Band]condBand{}}
	for _, r := range src.ActiveRows("affix/aptitude_bands") {
		ci.Apt = append(ci.Apt, aptBand{Min: cfgInt(r["min_bps"]), Max: cfgInt(r["max_bps"]), Weight: cfgInt(r["weight"])})
	}
	if err := ci.readAffixCounts(p, src); err != nil {
		return ci, err
	}
	if err := ci.readQual(p, src); err != nil {
		return ci, err
	}
	for _, r := range src.ActiveRows("combat/builds/build_band") {
		ci.Bands[build.Band(str(r["band_id"]))] = readCondBand(r)
	}
	if len(ci.Apt) == 0 {
		return ci, fmt.Errorf("sim: no aptitude bands")
	}
	thr, err := equivThreshold(src)
	if err != nil {
		return ci, err
	}
	ci.EquivShare = ci.aptShare(thr)
	ci.SourceTargets = readSourceTargets(src)
	return ci, nil
}

// equivThreshold is the equivalent-piece aptitude threshold (bps): the
// standard aptitude times one minus the set reserve. Every set must share
// one reserve (07 §6.1: 20%); the model has one threshold.
func equivThreshold(src bind.Source) (int64, error) {
	reserve := int64(-1)
	for _, r := range src.ActiveRows("set/sets") {
		v := cfgInt(r["reserved_budget"])
		if reserve >= 0 && v != reserve {
			return 0, fmt.Errorf("sim: set reserves differ (%d, %d)", reserve, v)
		}
		reserve = v
	}
	if reserve < 0 {
		return 0, fmt.Errorf("sim: no set reserve")
	}
	return int64(band.StandardAptitude) * (num.BPSScale - reserve) / num.BPSScale, nil
}

func (ci *CondData) readAffixCounts(p loot.Params, src bind.Source) error {
	ci.AffixCount = make([][]uint64, len(p.Grades))
	for _, r := range src.ActiveRows("affix/affix_roll_tables") {
		for _, x := range list(r["affix_count_table"]) {
			m := mp(x)
			gi := slices.Index(p.Grades, build.Grade(str(m["quality_id"])))
			if gi < 0 {
				continue
			}
			for _, w := range list(m["count_weights"]) {
				ci.AffixCount[gi] = append(ci.AffixCount[gi], uint64(cfgInt(w)))
			}
		}
	}
	for gi, w := range ci.AffixCount {
		if sumU(w) == 0 {
			return fmt.Errorf("sim: no affix count weights for grade %s", p.Grades[gi])
		}
	}
	return nil
}

func (ci *CondData) readQual(p loot.Params, src bind.Source) error {
	legal := map[string]int{}
	for _, r := range src.ActiveRows("affix/affixes") {
		for _, s := range list(r["eligible_slots"]) {
			legal[str(s)]++
		}
	}
	manual := map[string]string{}
	for _, r := range src.ActiveRows("class/classes") {
		if ms := list(r["manual_ids"]); len(ms) > 0 {
			manual[str(r["class_id"])] = str(ms[0])
		}
	}
	// Every manual's rows are active since DEC-2026-093; a class without
	// active rows would read the reference (first active) manual's.
	qual, ref := map[[2]string]int{}, map[string]int{}
	for _, r := range src.ActiveRows("combat/builds/qualified_affix_rule") {
		n := len(list(r["qualified_affix_ids"]))
		qual[[2]string{str(r["manual_id"]), str(r["slot_id"])}] = n
		if _, ok := ref[str(r["slot_id"])]; !ok {
			ref[str(r["slot_id"])] = n
		}
	}
	for _, c := range p.Classes {
		row := make([]slotQual, len(p.Slots))
		for si, s := range p.Slots {
			m, ok := qual[[2]string{manual[string(c)], string(s.Slot)}]
			if !ok {
				m, ok = ref[string(s.Slot)]
			}
			if !ok || legal[string(s.Slot)] == 0 {
				return fmt.Errorf("sim: no qualified affixes for class %s slot %s", c, s.Slot)
			}
			row[si] = slotQual{M: min(m, legal[string(s.Slot)]), N: legal[string(s.Slot)]}
		}
		ci.Qual = append(ci.Qual, row)
	}
	return nil
}

func readCondBand(r map[string]any) condBand {
	cb := condBand{KeyApt: cfgInt(r["key_slot_min_aptitude_bps"]), OtherApt: cfgInt(r["other_slot_min_aptitude_bps"]),
		Affixes: int(cfgInt(r["min_qualified_affix_count"]))}
	for _, s := range list(r["key_slot_ids"]) {
		cb.KeySlots = append(cb.KeySlots, build.SlotID(str(s)))
	}
	sr := mp(r["soul_requirement"])
	cb.SoulCount = int(cfgInt(sr["min_equipped_count"]))
	for _, x := range list(sr["realm_stages"]) {
		st := mp(x)
		cb.SoulStages = append(cb.SoulStages, band.SoulStage{From: build.RealmID(str(st["from_realm_id"])), Souls: int(cfgInt(st["min_equipped_count"]))})
	}
	for _, x := range list(sr["min_quality_souls"]) {
		cb.SoulBao += int(cfgInt(mp(x)["min_count"]))
	}
	if w := mp(sr["wild_quality_required"]); w != nil {
		cb.SoulXian = int(cfgInt(w["min_count"]))
	}
	return cb
}

func cfgInt(v any) int64 {
	n, _ := v.(int64)
	return n
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func mp(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// aptShare is P(aptitude ≥ thr) of a natural item (07 §5).
func (ci CondData) aptShare(thr int64) float64 {
	var tot, above float64
	for _, b := range ci.Apt {
		tot += float64(b.Weight)
		switch {
		case thr <= b.Min:
			above += float64(b.Weight)
		case thr < b.Max:
			above += float64(b.Weight) * float64(b.Max-thr) / float64(b.Max-b.Min)
		}
	}
	if tot == 0 {
		return 0
	}
	return above / tot
}

// condTimes is one character's hours: per equipment mask, and the soul.
type condTimes struct {
	items [condItemMasks]float32
	soul  float64
}

func (cw *condWorld) aggregate(res []condTimes) CondResult {
	out := CondResult{Band: cw.tg.Band, EnhanceHours: cw.enhance, CapHours: cw.capH}
	v := make([]float64, len(res))
	for m := range CondMask(condMasks) {
		reached := 0
		for i, r := range res {
			t := float64(r.items[m&(condItemMasks-1)])
			if m&CondEnhance != 0 {
				t = math.Max(t, cw.enhance)
			}
			if m&CondSoul != 0 {
				t = math.Max(t, r.soul)
			}
			if t > cw.capH {
				t = inf
			} else {
				reached++
			}
			v[i] = t
		}
		out.Rows = append(out.Rows, CondRow{Mask: m, Hours: pctOf(v), Reached: float64(reached) / float64(len(res))})
	}
	return out
}
