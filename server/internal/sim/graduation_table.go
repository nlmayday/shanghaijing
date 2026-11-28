package sim

import (
	"fmt"
	"slices"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// gradOutcome is one successful equipment draw as graduation sees it:
// indices into loot.Params.Slots, Classes, Grades, Sets and Uniques; -1 is
// none (class is set only for weapons).
type gradOutcome struct {
	slot, class, grade, set, unique int8
}

// outcomeDistribution is the exact distribution of one successful
// equipment draw of ev, following loot.ResolveDeath's equipment request
// step by step (10 §10.3; 21 §4, §6, §7): slot by weight, weapon class
// uniform, item level by weight, grade from loot.GradePool, then the set
// roll and, only when it missed, the unique roll, each over the source's
// candidates for the drawn slot and class. A draw without a base template
// is empty and missing from the result (its probability is lost, as in
// the rule). TestOutcomeTableMatchesResolveDeath keeps it in step with
// loot.ResolveDeath.
func outcomeDistribution(p loot.Params, ev loot.DeathEvent) (map[gradOutcome]float64, error) {
	realm, ok := realmOfNode(p, ev.Node)
	if !ok {
		return nil, fmt.Errorf("sim: no realm for node %d", ev.Node)
	}
	dist, err := loot.GradePool(p, ev)
	if err != nil {
		return nil, err
	}
	out := map[gradOutcome]float64{}
	slotTotal, gradeTotal, levelTotal := sumU(slotWeights(p)), sumU(dist.Weights), sumU(p.LevelWeights)
	if slotTotal == 0 || gradeTotal == 0 || levelTotal == 0 {
		return nil, fmt.Errorf("sim: empty slot, grade or level weights for %s", ev.MonsterID)
	}
	src := drawSource{p: p, sets: sourceSetIdx(p, ev), uniques: sourceUniqueIdx(p, ev),
		eligible: !ev.AutoBattle && slices.Contains(p.Replace.Tiers, ev.Tier), minGrade: slices.Index(p.Grades, p.Replace.MinGrade)}
	for si, sw := range p.Slots {
		for _, ci := range classChoices(p, sw.Slot) {
			class := build.ClassID("")
			pc := 1.0
			if ci >= 0 {
				class, pc = p.Classes[ci], 1/float64(len(p.Classes))
			}
			if !hasTemplate(p, realm, sw.Slot, class) {
				continue
			}
			for li, lw := range p.LevelWeights {
				level := (int(ev.Node)-1)*p.LevelsPerNode + 1 + li
				for gi, gw := range dist.Weights {
					if gw == 0 {
						continue
					}
					base := float64(sw.Weight) / float64(slotTotal) * pc * float64(lw) / float64(levelTotal) * float64(gw) / float64(gradeTotal)
					src.add(out, gradOutcome{slot: int8(si), class: int8(ci), grade: int8(gi), set: -1, unique: -1}, level, base)
				}
			}
		}
	}
	return out, nil
}

// drawSource holds what the replacement step of one death reads.
type drawSource struct {
	p        loot.Params
	sets     []int
	uniques  []int
	eligible bool
	minGrade int
}

// add spreads base over the replacement outcomes of o at level.
func (d drawSource) add(out map[gradOutcome]float64, o gradOutcome, level int, base float64) {
	r := d.p.Replace
	if !d.eligible || int(o.grade) < d.minGrade || level < r.SetLevelMin {
		out[o] += base
		return
	}
	sc := r.SetChance.Float64()
	if cands := d.setCands(o); len(cands) == 0 {
		out[o] += base * sc
	} else {
		for _, s := range cands {
			x := o
			x.set = int8(s)
			out[x] += base * sc / float64(len(cands))
		}
	}
	rest := base * (1 - sc)
	if level < r.UniqueLevelMin {
		out[o] += rest
		return
	}
	uc := r.UniqueChance.Float64()
	cands := d.uniqueCands(o)
	if len(cands) == 0 {
		out[o] += rest
		return
	}
	for _, u := range cands {
		x := o
		x.unique = int8(u)
		out[x] += rest * uc / float64(len(cands))
	}
	out[o] += rest * (1 - uc)
}

func (d drawSource) setCands(o gradOutcome) []int {
	slot := d.p.Slots[o.slot].Slot
	var out []int
	for _, si := range d.sets {
		s := d.p.Sets[si]
		if slices.Contains(s.Slots, slot) && (slot != d.p.WeaponSlot || s.Class == d.p.Classes[o.class]) {
			out = append(out, si)
		}
	}
	return out
}

func (d drawSource) uniqueCands(o gradOutcome) []int {
	slot := d.p.Slots[o.slot].Slot
	var out []int
	for _, ui := range d.uniques {
		u := d.p.Uniques[ui]
		if u.Slot == slot && (slot != d.p.WeaponSlot || u.Class == d.p.Classes[o.class]) {
			out = append(out, ui)
		}
	}
	return out
}

// variantMatches is loot's source-row variant rule.
func variantMatches(v loot.Variant, ev loot.DeathEvent) bool {
	switch v {
	case loot.VariantInstance:
		return !ev.FieldEvent
	case loot.VariantFieldEvent:
		return ev.FieldEvent
	}
	return true
}

// sourceSetIdx unions the set rows of the death's monster and variant in
// configuration order without repeats.
func sourceSetIdx(p loot.Params, ev loot.DeathEvent) []int {
	var out []int
	for _, s := range p.SetSources {
		if (s.Source != ev.MonsterID && (ev.MapID == "" || s.Source != ev.MapID)) || !variantMatches(s.Variant, ev) {
			continue
		}
		for _, id := range s.Sets {
			if i := slices.IndexFunc(p.Sets, func(d loot.SetDef) bool { return d.ID == id }); i >= 0 && !slices.Contains(out, i) {
				out = append(out, i)
			}
		}
	}
	return out
}

func sourceUniqueIdx(p loot.Params, ev loot.DeathEvent) []int {
	var out []int
	for _, s := range p.UniqueSources {
		if (s.Source != ev.MonsterID && (ev.MapID == "" || s.Source != ev.MapID)) || !variantMatches(s.Variant, ev) {
			continue
		}
		for _, id := range s.Uniques {
			if i := slices.IndexFunc(p.Uniques, func(d loot.UniqueDef) bool { return d.ID == id }); i >= 0 && !slices.Contains(out, i) {
				out = append(out, i)
			}
		}
	}
	return out
}

func classChoices(p loot.Params, slot build.SlotID) []int {
	if slot != p.WeaponSlot {
		return []int{-1}
	}
	out := make([]int, len(p.Classes))
	for i := range out {
		out[i] = i
	}
	return out
}

func hasTemplate(p loot.Params, realm build.RealmID, slot build.SlotID, class build.ClassID) bool {
	return slices.ContainsFunc(p.Templates, func(t loot.TemplateDef) bool { return t.Realm == realm && t.Slot == slot && t.Class == class })
}

func realmOfNode(p loot.Params, n build.Node) (build.RealmID, bool) {
	for _, r := range p.Realms {
		if n >= r.NodeMin && n <= r.NodeMax {
			return r.Realm, true
		}
	}
	return "", false
}

func slotWeights(p loot.Params) []uint64 {
	out := make([]uint64, len(p.Slots))
	for i, s := range p.Slots {
		out[i] = s.Weight
	}
	return out
}

func sumU(w []uint64) uint64 {
	var s uint64
	for _, x := range w {
		s += x
	}
	return s
}

// outcomeOf maps a generation request back to a table outcome.
func outcomeOf(p loot.Params, slot build.SlotID, tmpl build.TemplateID, g build.Grade, set build.SetID, u build.UniqueID) gradOutcome {
	o := gradOutcome{slot: int8(slices.IndexFunc(p.Slots, func(s loot.SlotWeight) bool { return s.Slot == slot })), class: -1,
		grade: int8(slices.Index(p.Grades, g)), set: -1, unique: -1}
	if slot == p.WeaponSlot {
		for _, t := range p.Templates {
			if t.ID == tmpl {
				o.class = int8(slices.Index(p.Classes, t.Class))
			}
		}
	}
	if set != "" {
		o.set = int8(slices.IndexFunc(p.Sets, func(d loot.SetDef) bool { return d.ID == set }))
	}
	if u != "" {
		o.unique = int8(slices.IndexFunc(p.Uniques, func(d loot.UniqueDef) bool { return d.ID == u }))
	}
	return o
}

// outcomeKeys are the marginal categories the cross-check compares.
func outcomeKeys(p loot.Params, o gradOutcome) []string {
	keys := []string{"slot=" + string(p.Slots[o.slot].Slot), "grade=" + string(p.Grades[o.grade])}
	if o.class >= 0 {
		keys = append(keys, "class="+string(p.Classes[o.class]))
	}
	if o.set >= 0 {
		keys = append(keys, "set="+string(p.Sets[o.set].ID))
	}
	if o.unique >= 0 {
		keys = append(keys, "unique="+string(p.Uniques[o.unique].ID))
	}
	return keys
}

// outcomeTable is a relevance-filtered outcome distribution ready for
// sampling: Rel is the probability that one successful draw is relevant.
type outcomeTable struct {
	out []gradOutcome
	cum []float64
	rel float64
}

func newOutcomeTable(dist map[gradOutcome]float64, keep func(gradOutcome) bool) outcomeTable {
	var t outcomeTable
	keys := make([]gradOutcome, 0, len(dist))
	for o := range dist {
		if keep(o) {
			keys = append(keys, o)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return lessOutcome(keys[i], keys[j]) })
	for _, o := range keys {
		t.rel += dist[o]
		t.out = append(t.out, o)
		t.cum = append(t.cum, t.rel)
	}
	return t
}

func lessOutcome(a, b gradOutcome) bool {
	x := [5]int8{a.slot, a.class, a.grade, a.set, a.unique}
	y := [5]int8{b.slot, b.class, b.grade, b.set, b.unique}
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}

// pick returns the outcome at u ∈ [0, 1) of the relevant mass.
func (t outcomeTable) pick(u float64) gradOutcome {
	x := u * t.rel
	i := sort.SearchFloat64s(t.cum, x)
	if i >= len(t.out) {
		i = len(t.out) - 1
	}
	if t.cum[i] == x && i+1 < len(t.out) {
		i++
	}
	return t.out[i]
}
