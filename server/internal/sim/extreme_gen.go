package sim

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

type itemSetRow = item.SetRow

// extremeStats defines the output, survival and tempo extremes: affix
// families and soul passives of these stats first, in this order (CBT-B03;
// D19 "攻击、暴击、技能增伤" / "生命、防御、减伤、自盾" / "冷却与灵力").
// The role extreme reads build_recommendation.affix_priority instead.
var extremeStats = map[extremeKind][]attr.StatID{
	kindOutput: {attr.StatAtkAverage, attr.StatPercentPen, attr.StatCritChance, attr.StatCritMult, attr.StatFlatPen,
		attr.StatDamageBonus, attr.StatAttackSpeed},
	kindSurvival: {attr.StatHPMax, attr.StatDef, attr.StatDamageReduction, attr.StatShieldBonus, attr.StatCritResist,
		attr.StatTenacity, attr.StatBasicLifesteal},
	kindTempo: {attr.StatCooldownReduction, attr.StatMPRegen, attr.StatMPMax, attr.StatAttackSpeed, attr.StatAtkAverage},
}

// familyOrder is the order affix families are taken for a slot: the
// extreme's families, then the manual's qualified families of the slot
// (so the G3 qualified-affix count holds).
func (e *CombatEnv) familyOrder(m build.ManualID, k extremeKind, slot build.SlotID) []build.AffixID {
	var out []build.AffixID
	if k == kindRole {
		out = slices.Clone(e.Extreme.Priority[m])
	} else {
		for _, st := range extremeStats[k] {
			for _, a := range e.Bundle.Item.Params.Affixes {
				if a.Stat == st && !a.Special {
					out = append(out, a.Affix)
				}
			}
		}
	}
	out = append(out, e.Extreme.Qualified[m][slot]...)
	var uniq []build.AffixID
	for _, a := range out {
		if !slices.Contains(uniq, a) {
			uniq = append(uniq, a)
		}
	}
	return uniq
}

// ceilingGrade is the item grade of a ceiling: the second highest by order
// (the highest regular grade) or the highest.
func (e *CombatEnv) ceilingGrade(c extremeCeiling) (build.Grade, error) {
	qs := slices.Clone(e.Bundle.Item.Params.Qualities)
	slices.SortFunc(qs, func(a, b item.QualityRow) int { return a.Order - b.Order })
	if len(qs) < 2 {
		return "", fmt.Errorf("sim: fewer than two item grades")
	}
	if c == ceilTopMax {
		return qs[len(qs)-1].Grade, nil
	}
	return qs[len(qs)-2].Grade, nil
}

// ceilingApt is a piece's aptitude: on the floor ceiling the G3 key-slot
// minimum for loose key pieces (build_band) and the standard 1.00 (07 §6)
// elsewhere; otherwise the closed top of the natural aptitude bands (07 §5).
// A sweep ceiling (apt<bps>) gives every piece that aptitude, loose key
// pieces at least the G3 floor.
func (e *CombatEnv) ceilingApt(c extremeCeiling, slot build.SlotID, loose bool) num.BPS {
	key := loose && slices.Contains(e.Extreme.KeySlots, slot)
	if a, ok := c.sweepApt(); ok {
		if key {
			return max(a, e.Extreme.KeyApt)
		}
		return a
	}
	if c != ceilHighFloor {
		bs := e.Bundle.Item.Params.AptitudeBands
		return bs[len(bs)-1].Max
	}
	if key {
		return e.Extreme.KeyApt
	}
	return num.BPSScale
}

// sweepPrefix names the aptitude-sweep ceilings: the highest regular grade
// with one aptitude on every piece and the G3 ruler souls.
const sweepPrefix = "apt"

func sweepCeiling(a num.BPS) extremeCeiling {
	return extremeCeiling(sweepPrefix + strconv.FormatInt(int64(a), 10))
}

func (c extremeCeiling) sweepApt() (num.BPS, bool) {
	s, ok := strings.CutPrefix(string(c), sweepPrefix)
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseInt(s, 10, 64)
	return num.BPS(v), err == nil && v > 0
}

// sweepPoints are the aptitude-band lower bounds above the standard 1.00
// and the closed top (07 §5).
func (e *CombatEnv) sweepPoints() []num.BPS {
	var out []num.BPS
	bs := e.Bundle.Item.Params.AptitudeBands
	for _, b := range bs {
		if b.Min > num.BPSScale {
			out = append(out, b.Min)
		}
	}
	return append(out, bs[len(bs)-1].Max)
}

// pieceReq is what one generated piece is made of.
type pieceReq struct {
	class  build.ClassID
	slot   build.SlotID
	set    build.SetID
	unique build.UniqueID
	grade  build.Grade
	apt    num.BPS
	order  []build.AffixID
	event  uint64 // RNG_GEN event of the over-budget handling
}

// extremePiece generates one piece the way item.Generate does, with every
// draw at its extreme legal outcome: the template of the slot and realm,
// the aptitude given, the most affixes the grade can roll (no more than
// the useful families), families in the given order under the slot pool
// and exclusion rules, the top tier the grade can roll, values from the
// tier tables, the initial base share; then rules/item's over-budget
// handling (item.FitBudget) and the top enhance level.
func (e *CombatEnv) extremePiece(r pieceReq) (build.EquipmentInstance, error) {
	ip := e.Bundle.Item.Params
	tmpl, err := e.template(r.slot, r.class)
	if err != nil {
		return build.EquipmentInstance{}, err
	}
	node := e.Ruler.Node
	inst := build.EquipmentInstance{TemplateID: tmpl, ItemLevel: int(node) * ip.LevelsPerNode, Node: node, Slot: r.slot,
		Grade: r.grade, Aptitude: r.apt, SetID: r.set, UniqueID: r.unique, SourceType: build.SourceDrop, RuleVersion: ip.Roll.Version}
	if inst.Affixes, err = e.extremeAffixes(r); err != nil {
		return inst, err
	}
	if inst.BaseShare, err = initialShare(ip, inst); err != nil {
		return inst, err
	}
	fit, err := item.FitBudget(ip, inst, contract.PlatformStreams{}, r.event)
	if err != nil {
		return inst, fmt.Errorf("sim: extreme %s: %w", r.slot, err)
	}
	out := fit.Instance
	out.EnhanceLevel = len(e.Bundle.Forge.Params.Levels)
	return out, nil
}

func (e *CombatEnv) extremeAffixes(r pieceReq) ([]build.Affix, error) {
	ip := e.Bundle.Item.Params
	lo, hi := weightRange(ip.Roll.Count[r.grade])
	_, tier := weightRange(ip.Roll.Tier[r.grade])
	if hi < 0 || tier < 0 {
		return nil, fmt.Errorf("sim: grade %s has no affix count or tier", r.grade)
	}
	blocked := e.blockedBy(r.unique)
	var chosen []build.AffixID
	pick := func(ids []build.AffixID, n int) {
		for _, id := range ids {
			if len(chosen) >= n {
				return
			}
			if slices.Contains(ip.Roll.Pools[r.slot], id) && !slices.Contains(chosen, id) && !slices.Contains(blocked, id) &&
				!excluded(ip, r.slot, chosen, id) {
				chosen = append(chosen, id)
			}
		}
	}
	pick(r.order, hi)
	if len(chosen) < lo {
		pick(ip.Roll.Pools[r.slot], lo)
	}
	out := make([]build.Affix, 0, len(chosen))
	for _, id := range chosen {
		v, err := item.AffixValue(ip, id, tier+1, e.Ruler.Node)
		if err != nil {
			return nil, err
		}
		out = append(out, build.Affix{AffixID: id, Tier: tier + 1, Value: v})
	}
	return out, nil
}

// weightRange returns the first and last index with a positive weight
// (-1, -1 when none).
func weightRange(w []uint64) (int, int) {
	lo, hi := -1, -1
	for i, x := range w {
		if x > 0 {
			if lo < 0 {
				lo = i
			}
			hi = i
		}
	}
	return lo, hi
}

// excluded reports whether an exclusion group already holds its maximum
// of id's group on the piece (07 §7.1; coexist-only slots exempt).
func excluded(ip item.Params, slot build.SlotID, chosen []build.AffixID, id build.AffixID) bool {
	for _, ex := range ip.Exclusions {
		if !slices.Contains(ex.Members, id) || slices.Contains(ex.CoexistOnly, slot) {
			continue
		}
		n := 0
		for _, c := range chosen {
			if slices.Contains(ex.Members, c) {
				n++
			}
		}
		if n >= ex.Max {
			return true
		}
	}
	return false
}

// blockedBy lists the families an exclusion group forbids next to the
// unique's effect cooldown group (07 §10).
func (e *CombatEnv) blockedBy(u build.UniqueID) []build.AffixID {
	ip := e.Bundle.Item.Params
	var group string
	for _, row := range ip.Uniques {
		if row.Unique != u {
			continue
		}
		for _, ef := range ip.Effects {
			if ef.Effect == row.Effect {
				group = ef.CooldownGroup
			}
		}
	}
	var out []build.AffixID
	for _, ex := range ip.Exclusions {
		if group != "" && slices.Contains(ex.ConflictGroups, group) {
			out = append(out, ex.Members...)
		}
	}
	return out
}

// initialShare is the share item.Generate starts from: the nominal base
// share capped by the equipment type's maximum (07 §6.1).
func initialShare(ip item.Params, inst build.EquipmentInstance) (num.BPS, error) {
	n, err := item.NominalBaseShare(ip, inst.Slot)
	if err != nil {
		return 0, err
	}
	v, err := n.MulInt(num.BPSScale).Round(num.HalfUp)
	if err != nil {
		return 0, err
	}
	t := item.EquipNormal
	switch {
	case inst.UniqueID != "":
		t = item.EquipUnique
	case inst.SetID != "":
		t = item.EquipSetMember
	}
	s, ok := ip.Shares[t]
	if !ok {
		return 0, fmt.Errorf("sim: no share range for %s", t)
	}
	return min(num.BPS(v), s.BaseMax), nil
}

// template is the first template of the slot at the node's realm that the
// class may wear.
func (e *CombatEnv) template(slot build.SlotID, class build.ClassID) (build.TemplateID, error) {
	realm, err := e.realmOf(e.Ruler.Node)
	if err != nil {
		return "", err
	}
	for _, t := range e.Bundle.Item.Params.Templates {
		if t.Slot == slot && t.Realm == realm && (len(t.Classes) == 0 || slices.Contains(t.Classes, class)) {
			return t.Template, nil
		}
	}
	return "", fmt.Errorf("sim: no %s template for %s at %s", slot, class, realm)
}

// genEvent is the RNG_GEN event of one piece of a build: derived from the
// build key and slot through the platform random source, so a key always
// rebuilds the same pieces.
func genEvent(spec extremeSpec, slot int) uint64 {
	return rng.NewCombat(spec.GenSeed, uint64(slot), "shj-sim/extreme-gen/"+spec.Key()).Uint64()
}

// extremeLoadout builds the loadout a spec names.
func (e *CombatEnv) extremeLoadout(spec extremeSpec) (build.Loadout, error) {
	mk, ok := e.Kit.Manuals[spec.Manual]
	if !ok {
		return build.Loadout{}, fmt.Errorf("sim: unknown manual %s", spec.Manual)
	}
	l, err := e.layout(spec.Manual, mk.Class, spec.Layout)
	if err != nil {
		return build.Loadout{}, err
	}
	grade, err := e.ceilingGrade(spec.Ceiling)
	if err != nil {
		return build.Loadout{}, err
	}
	lo := build.Loadout{Node: e.Ruler.Node, Class: mk.Class, Manual: spec.Manual}
	for si, s := range e.Bundle.Item.Params.Slots {
		r := pieceReq{class: mk.Class, slot: s.Slot, set: l.Sets[s.Slot], unique: spec.unique(s.Slot), grade: grade,
			order: e.familyOrder(spec.Manual, spec.Kind, s.Slot), event: genEvent(spec, si)}
		if r.unique != "" {
			r.set = ""
		}
		r.apt = e.ceilingApt(spec.Ceiling, s.Slot, r.set == "")
		p, err := e.extremePiece(r)
		if err != nil {
			return build.Loadout{}, err
		}
		lo.Equipment = append(lo.Equipment, p)
	}
	if lo.Souls, err = e.extremeSouls(spec); err != nil {
		return build.Loadout{}, err
	}
	for _, c := range mk.Bar {
		lo.SkillBar = append(lo.SkillBar, c.SkillID)
	}
	return lo, nil
}

// extremeSouls are the manual's 23 §5 souls (natal, second active,
// passive slot): on the floor ceiling the grades and aptitude of the G3
// ruler souls (ruler_loadout); otherwise the natal grade of the realm
// (soul.NatalGrade), the build slots at the ceiling grade capped by the
// wild category maximum, and the closed top aptitude. Passives: the role
// extreme keeps the ruler passives (DEC-2026-096); the others take the
// species' legal passive of the extreme's stats.
func (e *CombatEnv) extremeSouls(spec extremeSpec) ([]build.SoulInstance, error) {
	sp := e.Bundle.Soul.Params
	row, ok := e.Loadout.Souls[e.Extreme.Band]
	plan, okp := e.Loadout.Plans[spec.Manual]
	if !ok || !okp {
		return nil, fmt.Errorf("sim: no %s souls for %s", e.Extreme.Band, spec.Manual)
	}
	realm, err := e.realmOf(e.Ruler.Node)
	if err != nil {
		return nil, err
	}
	grades, apt := append([]build.Grade{row.Natal}, row.Slots...), row.Aptitude
	if _, sweep := spec.Ceiling.sweepApt(); spec.Ceiling != ceilHighFloor && !sweep {
		if grades, err = e.maxSoulGrades(spec.Ceiling, realm, len(grades)); err != nil {
			return nil, err
		}
		apt = sp.Bands[len(sp.Bands)-1].Max
	}
	species := []build.SpeciesID{plan.Natal, plan.Second, plan.Third}
	var out []build.SoulInstance
	for i, g := range grades[:min(len(grades), len(species))] {
		s, err := e.soulSpecies(species[i])
		if err != nil {
			return nil, err
		}
		inst := build.SoulInstance{SpeciesID: species[i], ActiveSkillID: s.Skill.SkillID, Grade: g, Aptitude: apt,
			SoulRealm: realm, SourceType: build.SourceDrop, SourceCategory: build.SoulCategory(soul.CategoryWild),
			EquippedSlot: string(build.SoulSlotBuild), ActiveEnabled: i < activeSouls, Compatibility: sp.CompatibilityMax,
			PassiveAffix: e.extremePassive(spec, i, species[i])}
		if i == 0 {
			inst.SourceType, inst.SourceCategory, inst.EquippedSlot = "", build.SoulCategory(soul.CategoryNatal), string(build.SoulSlotNatal)
		}
		out = append(out, inst)
	}
	return out, nil
}

func (e *CombatEnv) maxSoulGrades(c extremeCeiling, realm build.RealmID, n int) ([]build.Grade, error) {
	sp := e.Bundle.Soul.Params
	natal, err := soul.NatalGrade(sp, realm)
	if err != nil {
		return nil, err
	}
	want, err := e.ceilingGrade(c)
	if err != nil {
		return nil, err
	}
	order := map[build.Grade]int{}
	for _, g := range sp.Grades {
		order[g.Grade] = g.Order
	}
	wild := want
	for _, cat := range sp.Categories {
		if cat.Category == soul.CategoryWild && order[cat.MaxGrade] < order[want] {
			wild = cat.MaxGrade
		}
	}
	if _, ok := order[wild]; !ok {
		return nil, fmt.Errorf("sim: soul grade %s unknown", wild)
	}
	out := []build.Grade{natal}
	for len(out) < n {
		out = append(out, wild)
	}
	return out, nil
}

func (e *CombatEnv) extremePassive(spec extremeSpec, i int, sp build.SpeciesID) build.PassiveID {
	if spec.Kind == kindRole {
		if ps := e.Loadout.Souls[e.Extreme.Band].Passives[spec.Manual]; i < len(ps) {
			return ps[i]
		}
	}
	stats := extremeStats[spec.Kind]
	if spec.Kind == kindRole {
		stats = extremeStats[kindOutput]
	}
	var first build.PassiveID
	for _, st := range stats {
		for _, p := range e.Bundle.Soul.Params.Passives {
			if len(p.Species) > 0 && !slices.Contains(p.Species, sp) {
				continue
			}
			if first == "" {
				first = p.Passive
			}
			if slices.Contains(p.Stats, st) && p.Condition == "" {
				return p.Passive
			}
		}
	}
	return first // every soul rolls one passive (08 §8)
}
