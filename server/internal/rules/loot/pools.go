package loot

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Steps inside one equipment draw (offsets from its draw index).
const (
	stepSlot       = 1
	stepClass      = 2
	stepLevel      = 3
	stepSetRoll    = 4
	stepSetPick    = 5
	stepUniqueRoll = 6
	stepUniquePick = 7
)

// Roll step names of an equipment draw.
const (
	StepSlot       = "LOOT_SLOT"
	StepClass      = "LOOT_WEAPON_CLASS"
	StepLevel      = "LOOT_ITEM_LEVEL"
	StepGrade      = "LOOT_GRADE"
	StepSetRoll    = "LOOT_SET_ROLL"
	StepSetPick    = "LOOT_SET_PICK"
	StepUniqueRoll = "LOOT_UNIQUE_ROLL"
	StepUniquePick = "LOOT_UNIQUE_PICK"
)

// QualityPool is one quality_pools row: integer weights in Params.Grades
// order (02_requirements/10 §10.1).
type QualityPool struct {
	ID      string
	Weights []uint64
}

// PoolRule selects the grade pool of a death: the first rule whose cave
// tier and monster tier match (empty matches anything) wins.
type PoolRule struct {
	CaveTier string
	Tier     Tier
	Pool     string
}

// LuckRule is LUCK-EQUIP-V1 (02_requirements/07 §10.1): on an ordinary
// equipment draw the Boosted weight is multiplied by 1 + min(Cap, PerPoint×L)
// and the added weight comes out of Donor; L is capped at MaxLuck.
type LuckRule struct {
	PerPoint num.BPS
	Cap      num.BPS
	MaxLuck  int64
	Boosted  build.Grade
	Donor    build.Grade
	Tiers    []Tier // tiers whose draws count as ordinary
}

// SlotWeight is one slot's draw weight (10 §10.3: equal).
type SlotWeight struct {
	Slot   build.SlotID
	Weight uint64
}

// TemplateDef is a base template: realm series, slot and weapon class.
type TemplateDef struct {
	ID    build.TemplateID
	Realm build.RealmID
	Slot  build.SlotID
	Class build.ClassID // weapons only
}

// ReplaceRule is the set and unique replacement of 10 §10.3 and 21 §6–§7.
type ReplaceRule struct {
	SetChance      num.BPS
	UniqueChance   num.BPS
	SetLevelMin    int         // item level from which set replacement runs
	UniqueLevelMin int         // item level from which unique replacement runs
	MinGrade       build.Grade // grade at least this
	Tiers          []Tier      // elite and above
}

// SetDef lists a set's member slots; class sets also bind the weapon class.
type SetDef struct {
	ID    build.SetID
	Class build.ClassID
	Slots []build.SlotID
}

// UniqueDef is a unique template's slot and weapon class.
type UniqueDef struct {
	ID    build.UniqueID
	Slot  build.SlotID
	Class build.ClassID
}

// Variant is a source row's version of its monster (set/sources.variant):
// empty applies to every death, VariantInstance only outside field events,
// VariantFieldEvent only to field-event deaths (21 §6, §7; ISS-116).
type Variant string

// Source row variants.
const (
	VariantAny        Variant = ""
	VariantInstance   Variant = "INSTANCE"
	VariantFieldEvent Variant = "FIELD_EVENT"
)

// SetSource lists the legal sets of a source (monster ID or map ID).
type SetSource struct {
	Source  string
	Variant Variant
	Sets    []build.SetID
}

// UniqueSource lists the legal uniques of a source.
type UniqueSource struct {
	Source  string
	Variant Variant
	Uniques []build.UniqueID
}

func (p Params) gradeIndex(g build.Grade) int { return slices.Index(p.Grades, g) }

func (p Params) validateExtensions() error {
	if len(p.Grades) == 0 || p.PoolTotal == 0 {
		return fmt.Errorf("%w: grades and pool total required", ErrInvalidParams)
	}
	pools := map[string]bool{}
	for _, q := range p.QualityPools {
		var sum uint64
		for _, w := range q.Weights {
			sum += w
		}
		if len(q.Weights) != len(p.Grades) || sum != p.PoolTotal {
			return fmt.Errorf("%w: pool %s: %d weights summing to %d", ErrInvalidParams, q.ID, len(q.Weights), sum)
		}
		pools[q.ID] = true
	}
	for _, r := range p.PoolSelect {
		if !pools[r.Pool] {
			return fmt.Errorf("%w: pool rule names unknown pool %q", ErrInvalidParams, r.Pool)
		}
	}
	l := p.Luck
	if l.PerPoint < 0 || !l.Cap.IsProbability() || l.MaxLuck < 0 || p.gradeIndex(l.Boosted) < 0 || p.gradeIndex(l.Donor) < 0 {
		return fmt.Errorf("%w: luck rule", ErrInvalidParams)
	}
	if p.LevelsPerNode < 1 || len(p.LevelWeights) != p.LevelsPerNode || len(p.Slots) == 0 || len(p.Classes) == 0 {
		return fmt.Errorf("%w: level weights, slots or classes", ErrInvalidParams)
	}
	slots := map[build.SlotID]bool{}
	for _, s := range p.Slots {
		slots[s.Slot] = true
	}
	for _, t := range p.Templates {
		if !slots[t.Slot] {
			return fmt.Errorf("%w: template %s slot %q", ErrInvalidParams, t.ID, t.Slot)
		}
	}
	if err := p.validateReplace(slots); err != nil {
		return err
	}
	return p.validateSouls()
}

func (p Params) validateReplace(slots map[build.SlotID]bool) error {
	r := p.Replace
	if !r.SetChance.IsProbability() || !r.UniqueChance.IsProbability() || p.gradeIndex(r.MinGrade) < 0 {
		return fmt.Errorf("%w: replacement rule", ErrInvalidParams)
	}
	sets := map[build.SetID]bool{}
	for _, s := range p.Sets {
		for _, sl := range s.Slots {
			if !slots[sl] {
				return fmt.Errorf("%w: set %s slot %q", ErrInvalidParams, s.ID, sl)
			}
		}
		sets[s.ID] = true
	}
	uniques := map[build.UniqueID]bool{}
	for _, u := range p.Uniques {
		if !slots[u.Slot] {
			return fmt.Errorf("%w: unique %s slot %q", ErrInvalidParams, u.ID, u.Slot)
		}
		uniques[u.ID] = true
	}
	for _, s := range p.SetSources {
		for _, id := range s.Sets {
			if !sets[id] {
				return fmt.Errorf("%w: source %s names unknown set %s", ErrInvalidParams, s.Source, id)
			}
		}
	}
	for _, s := range p.UniqueSources {
		for _, id := range s.Uniques {
			if !uniques[id] {
				return fmt.Errorf("%w: source %s names unknown unique %s", ErrInvalidParams, s.Source, id)
			}
		}
	}
	return nil
}

// GradeDistribution is the grade pool of one death: Base is the filtered
// pool without luck, Weights the final weights (both published, 07 §10.1).
type GradeDistribution struct {
	PoolID  string
	Base    []uint64
	Weights []uint64
}

func (p Params) poolFor(ev DeathEvent) (QualityPool, error) {
	for _, r := range p.PoolSelect {
		if (r.CaveTier == "" || r.CaveTier == ev.CaveTier) && (r.Tier == "" || r.Tier == ev.Tier) {
			if r.CaveTier == "" && ev.CaveTier != "" && r.Tier == "" {
				// The catch-all field rule must not swallow a cave without its own rule.
				continue
			}
			for _, q := range p.QualityPools {
				if q.ID == r.Pool {
					return q, nil
				}
			}
		}
	}
	return QualityPool{}, fmt.Errorf("%w: no grade pool for tier %s cave %q", ErrInvalidEvent, ev.Tier, ev.CaveTier)
}

// GradePool returns the grade distribution of a death (10 §10.1, §8 step 6;
// 07 §10.1): the pool of its source; top grades removed unless the monster
// is a manually fought elite or above (removed weight is simply dropped, so
// the rest renormalises without upward compensation); then luck on
// ordinary draws.
func GradePool(p Params, ev DeathEvent) (GradeDistribution, error) {
	q, err := p.poolFor(ev)
	if err != nil {
		return GradeDistribution{}, err
	}
	base := slices.Clone(q.Weights)
	if ev.AutoBattle || !slices.Contains(p.TopGradeTiers, ev.Tier) {
		for _, g := range p.TopGrades {
			if i := p.gradeIndex(g); i >= 0 {
				base[i] = 0
			}
		}
	}
	w := slices.Clone(base)
	if slices.Contains(p.Luck.Tiers, ev.Tier) && ev.Luck > 0 {
		l := min(ev.Luck, p.Luck.MaxLuck)
		bonus := min(int64(p.Luck.Cap), int64(p.Luck.PerPoint)*l)
		bi, di := p.gradeIndex(p.Luck.Boosted), p.gradeIndex(p.Luck.Donor)
		added, err := num.MulDiv(int64(w[bi]), bonus, num.BPSScale, num.Floor)
		if err != nil {
			return GradeDistribution{}, err
		}
		added = min(added, int64(w[di]))
		w[bi] += uint64(added)
		w[di] -= uint64(added)
	}
	return GradeDistribution{PoolID: q.ID, Base: base, Weights: w}, nil
}

func (p Params) template(realm build.RealmID, slot build.SlotID, class build.ClassID) (build.TemplateID, bool) {
	for _, t := range p.Templates {
		if t.Realm == realm && t.Slot == slot && t.Class == class {
			return t.ID, true
		}
	}
	return "", false
}

// pick draws one weighted choice on RNG_LOOT and records the step.
func pick(s contract.Streams, ev DeathEvent, seq uint64, step, pool string, weights []uint64, roll *Roll) (int, bool) {
	st := s.Loot(ev.EventID, seq)
	i, err := st.WeightedPick(weights)
	if err != nil {
		return 0, false
	}
	roll.Path = append(roll.Path, contract.RollStep{Step: step, Stream: st.Audit(), Value: uint64(i), PoolID: pool, Result: fmt.Sprint(i)})
	return i, true
}

func uniform(n int) []uint64 {
	w := make([]uint64, n)
	for i := range w {
		w[i] = 1
	}
	return w
}

// equipmentRequest fills one successful equipment draw (10 §10.3; 21 §4,
// §6, §7): slot, weapon class, item level and base template on RNG_LOOT;
// the grade on RNG_GEN step item.GenStepGrade; then set or unique
// replacement on RNG_LOOT. A step without a legal candidate empties the draw;
// a replacement without a legal candidate keeps the base template.
func (p Params) equipmentRequest(ev DeathEvent, rp RealmProfile, gen, seq uint64, s contract.Streams, roll *Roll) (item.GenerateRequest, bool, error) {
	slotW := make([]uint64, len(p.Slots))
	for i, sw := range p.Slots {
		slotW[i] = sw.Weight
	}
	si, ok := pick(s, ev, seq+stepSlot, StepSlot, "slots", slotW, roll)
	if !ok {
		return item.GenerateRequest{}, false, nil
	}
	slot := p.Slots[si].Slot
	var class build.ClassID
	if slot == p.WeaponSlot {
		ci, _ := pick(s, ev, seq+stepClass, StepClass, "classes", uniform(len(p.Classes)), roll)
		class = p.Classes[ci]
	}
	tmpl, ok := p.template(rp.Realm, slot, class)
	if !ok {
		return item.GenerateRequest{}, false, nil
	}
	li, _ := pick(s, ev, seq+stepLevel, StepLevel, "item_levels", p.LevelWeights, roll)
	level := (int(ev.Node)-1)*p.LevelsPerNode + 1 + li
	dist, err := GradePool(p, ev)
	if err != nil {
		return item.GenerateRequest{}, false, err
	}
	gs := s.Gen(gen, item.GenStepGrade)
	gi, err := gs.WeightedPick(dist.Weights)
	if err != nil {
		return item.GenerateRequest{}, false, nil
	}
	grade := p.Grades[gi]
	roll.Path = append(roll.Path, contract.RollStep{Step: StepGrade, Stream: gs.Audit(), Value: uint64(gi), PoolID: dist.PoolID, FilteredPoolHash: poolHash(dist), Result: string(grade)})
	roll.ResultTemplate, roll.Quality, roll.FilteredPoolHash = tmpl, grade, poolHash(dist)
	req := item.GenerateRequest{GenEventID: gen, Template: tmpl, Slot: slot, ItemLevel: level, Node: ev.Node, Grade: grade, Source: sourceInfo(ev)}
	req.SetID, req.UniqueID = p.replace(ev, slot, class, level, gi, s, seq, roll)
	req.Prior = roll.Path
	return req, true, nil
}

// poolHash is a stable fingerprint of a filtered pool for the audit event.
func poolHash(d GradeDistribution) string {
	var b strings.Builder
	b.WriteString(d.PoolID)
	for _, w := range d.Weights {
		fmt.Fprintf(&b, ":%d", w)
	}
	return b.String()
}

func (p Params) replaceEligible(ev DeathEvent, gradeIdx int) bool {
	r := p.Replace
	return !ev.AutoBattle && slices.Contains(r.Tiers, ev.Tier) && gradeIdx >= p.gradeIndex(r.MinGrade)
}

// replace runs the set roll (item level ≥ SetLevelMin) and, only when it
// missed, the unique roll (item level ≥ UniqueLevelMin). Candidates are the
// source's legal templates holding the drawn slot (and, for weapons, the
// drawn class); none means the base template stays.
func (p Params) replace(ev DeathEvent, slot build.SlotID, class build.ClassID, level, gradeIdx int, s contract.Streams, seq uint64, roll *Roll) (build.SetID, build.UniqueID) {
	if !p.replaceEligible(ev, gradeIdx) || level < p.Replace.SetLevelMin {
		return "", ""
	}
	if chanceStep(s, ev, seq+stepSetRoll, StepSetRoll, p.Replace.SetChance, roll) {
		var cands []build.SetID
		for _, id := range p.sourceSets(ev) {
			if d, ok := p.set(id); ok && slices.Contains(d.Slots, slot) && (slot != p.WeaponSlot || d.Class == class) {
				cands = append(cands, id)
			}
		}
		if len(cands) == 0 {
			return "", ""
		}
		i, _ := pick(s, ev, seq+stepSetPick, StepSetPick, "sets", uniform(len(cands)), roll)
		return cands[i], ""
	}
	if level < p.Replace.UniqueLevelMin || !chanceStep(s, ev, seq+stepUniqueRoll, StepUniqueRoll, p.Replace.UniqueChance, roll) {
		return "", ""
	}
	var cands []build.UniqueID
	for _, id := range p.sourceUniques(ev) {
		if u, ok := p.unique(id); ok && u.Slot == slot && (slot != p.WeaponSlot || u.Class == class) {
			cands = append(cands, id)
		}
	}
	if len(cands) == 0 {
		return "", ""
	}
	i, _ := pick(s, ev, seq+stepUniquePick, StepUniquePick, "uniques", uniform(len(cands)), roll)
	return "", cands[i]
}

func chanceStep(s contract.Streams, ev DeathEvent, seq uint64, step string, c num.BPS, roll *Roll) bool {
	st := s.Loot(ev.EventID, seq)
	v := st.Uint64N(num.BPSScale)
	roll.Path = append(roll.Path, contract.RollStep{Step: step, Stream: st.Audit(), Value: v})
	return v < uint64(c)
}

// matches reports whether a source row of this variant applies to the death.
func (v Variant) matches(ev DeathEvent) bool {
	switch v {
	case VariantInstance:
		return !ev.FieldEvent
	case VariantFieldEvent:
		return ev.FieldEvent
	}
	return true
}

func sourceMatches(source string, v Variant, ev DeathEvent) bool {
	return (source == ev.MonsterID || (ev.MapID != "" && source == ev.MapID)) && v.matches(ev)
}

// sourceSets unions every source row matching the death and its variant,
// in configuration order without repeats (ISS-116, DEC-2026-085).
func (p Params) sourceSets(ev DeathEvent) []build.SetID {
	var out []build.SetID
	for _, s := range p.SetSources {
		if !sourceMatches(s.Source, s.Variant, ev) {
			continue
		}
		for _, id := range s.Sets {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// sourceUniques is sourceSets for uniques.
func (p Params) sourceUniques(ev DeathEvent) []build.UniqueID {
	var out []build.UniqueID
	for _, s := range p.UniqueSources {
		if !sourceMatches(s.Source, s.Variant, ev) {
			continue
		}
		for _, id := range s.Uniques {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// hasFieldVariant reports whether a source row names the field-event
// version of the monster, which reachability then enumerates as well.
func (p Params) hasFieldVariant(monster string) bool {
	for _, s := range p.SetSources {
		if s.Source == monster && s.Variant == VariantFieldEvent {
			return true
		}
	}
	for _, s := range p.UniqueSources {
		if s.Source == monster && s.Variant == VariantFieldEvent {
			return true
		}
	}
	return false
}

func (p Params) set(id build.SetID) (SetDef, bool) {
	for _, s := range p.Sets {
		if s.ID == id {
			return s, true
		}
	}
	return SetDef{}, false
}

func (p Params) unique(id build.UniqueID) (UniqueDef, bool) {
	for _, u := range p.Uniques {
		if u.ID == id {
			return u, true
		}
	}
	return UniqueDef{}, false
}

// EquipmentExpectation is the analytic equipment yield of identical kills.
type EquipmentExpectation struct {
	Total          float64
	ByGrade        map[build.Grade]float64
	PerSlot        map[build.SlotID]float64
	PerClassWeapon float64 // weapons of one named class
}

// ExpectedEquipment returns the equipment expectation of kills deaths like
// ev (00 §4; BG-07): draws × chance, split by the final grade pool, the
// slot weights and the equal class weights.
func ExpectedEquipment(p Params, ev DeathEvent, kills int64) (EquipmentExpectation, error) {
	tp, err := p.tier(ev.Tier)
	if err != nil {
		return EquipmentExpectation{}, err
	}
	dist, err := GradePool(p, ev)
	if err != nil {
		return EquipmentExpectation{}, err
	}
	total := num.ProductF(float64(kills), float64(tp.EquipRolls), tp.EquipChance.Float64())
	out := EquipmentExpectation{Total: total, ByGrade: map[build.Grade]float64{}, PerSlot: map[build.SlotID]float64{}}
	var gsum, ssum uint64
	for _, w := range dist.Weights {
		gsum += w
	}
	for i, w := range dist.Weights {
		out.ByGrade[p.Grades[i]] = total * float64(w) / float64(gsum)
	}
	for _, s := range p.Slots {
		ssum += s.Weight
	}
	for _, s := range p.Slots {
		out.PerSlot[s.Slot] = total * float64(s.Weight) / float64(ssum)
	}
	out.PerClassWeapon = out.PerSlot[p.WeaponSlot] / float64(len(p.Classes))
	return out, nil
}
