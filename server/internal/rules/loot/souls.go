package loot

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// Steps inside one soul draw and their roll names.
const (
	stepSpecies = 1

	StepSpecies   = "LOOT_SOUL_SPECIES"
	StepSoulGrade = "LOOT_SOUL_GRADE"
)

// SpeciesWeight is one entry of a species pool.
type SpeciesWeight struct {
	Species build.SpeciesID
	Weight  uint64
}

// RegionSpecies is one row of 02_requirements/08 §11.2.
type RegionSpecies struct {
	Region string
	Common []build.SpeciesID
	Rare   []build.SpeciesID
}

// MonsterDef is the part of monster_templates loot reads: rank, region,
// cave, node range and an explicit species pool (soul_species_pool) when
// the design gives one (10 §3.6, §3.7). FieldEvent marks the public field
// event version of a raid boss.
type MonsterDef struct {
	ID         string
	Tier       Tier
	Region     string
	CaveTier   string
	MapID      string
	NodeMin    build.Node
	NodeMax    build.Node
	FieldEvent bool
	Species    []SpeciesWeight
}

func (p Params) validateSouls() error {
	for _, q := range p.SoulQualityPools {
		var sum uint64
		for _, w := range q.Weights {
			sum += w
		}
		if len(q.Weights) != len(p.Grades) || sum != p.SoulPoolTotal {
			return fmt.Errorf("%w: soul pool %s: %d weights summing to %d", ErrInvalidParams, q.ID, len(q.Weights), sum)
		}
	}
	for _, r := range p.SoulPoolSelect {
		if !slices.ContainsFunc(p.SoulQualityPools, func(q QualityPool) bool { return q.ID == r.Pool }) {
			return fmt.Errorf("%w: soul pool rule names unknown pool %q", ErrInvalidParams, r.Pool)
		}
	}
	for _, m := range p.Monsters {
		if _, err := p.tier(m.Tier); err != nil || m.NodeMin < 1 || m.NodeMax < m.NodeMin {
			return fmt.Errorf("%w: monster %s tier or node range", ErrInvalidParams, m.ID)
		}
	}
	return nil
}

func (p Params) region(id string) RegionSpecies {
	for _, r := range p.Regions {
		if r.Region == id {
			return r
		}
	}
	return RegionSpecies{Region: id}
}

func (p Params) monster(id string) (MonsterDef, bool) {
	for _, m := range p.Monsters {
		if m.ID == id {
			return m, true
		}
	}
	return MonsterDef{}, false
}

// soulsBlocked: the instance version of a raid boss yields no natural soul.
func (p Params) soulsBlocked(ev DeathEvent) bool {
	return slices.Contains(p.InstanceNoSoulTiers, ev.Tier) && !ev.FieldEvent
}

// SpeciesPool returns the species a death may yield (08 §11.2): the
// monster's explicit pool when configured, otherwise the region's common
// species, plus its rare species for rare monsters, region bosses and field
// events. Region pools weigh species equally (the design gives no weights).
func SpeciesPool(p Params, ev DeathEvent) ([]SpeciesWeight, error) {
	if m, ok := p.monster(ev.MonsterID); ok && len(m.Species) > 0 {
		return slices.Clone(m.Species), nil
	}
	r := p.region(ev.Region)
	ids := slices.Clone(r.Common)
	if ev.FieldEvent || slices.Contains(p.RareSpeciesTiers, ev.Tier) {
		for _, s := range r.Rare {
			if !slices.Contains(ids, s) {
				ids = append(ids, s)
			}
		}
	}
	out := make([]SpeciesWeight, 0, len(ids))
	for _, s := range ids {
		out = append(out, SpeciesWeight{Species: s, Weight: 1})
	}
	return out, nil
}

func (p Params) soulPool(ev DeathEvent) (QualityPool, error) {
	for _, r := range p.SoulPoolSelect {
		if r.CaveTier == ev.CaveTier || (r.CaveTier == "" && ev.CaveTier == "") {
			for _, q := range p.SoulQualityPools {
				if q.ID == r.Pool {
					return q, nil
				}
			}
		}
	}
	return QualityPool{}, fmt.Errorf("%w: no soul pool for cave %q", ErrInvalidEvent, ev.CaveTier)
}

// soulRequest fills one successful soul draw: species on RNG_LOOT, grade
// from the scene's soul pool on RNG_GEN step soul.GenStepGrade (08 §11.1;
// 10 §10.2). No legal species or grade empties the draw.
func (p Params) soulRequest(ev DeathEvent, rp RealmProfile, gen, seq uint64, s contract.Streams, roll *Roll) (soul.GenerateRequest, bool, error) {
	pool, err := SpeciesPool(p, ev)
	if err != nil {
		return soul.GenerateRequest{}, false, err
	}
	w := make([]uint64, len(pool))
	for i, x := range pool {
		w[i] = x.Weight
	}
	si, ok := pick(s, ev, seq+stepSpecies, StepSpecies, "species", w, roll)
	if !ok {
		return soul.GenerateRequest{}, false, nil
	}
	q, err := p.soulPool(ev)
	if err != nil {
		return soul.GenerateRequest{}, false, err
	}
	gs := s.Gen(gen, soul.GenStepGrade)
	gi, err := gs.WeightedPick(q.Weights)
	if err != nil {
		return soul.GenerateRequest{}, false, nil
	}
	grade := p.Grades[gi]
	roll.Path = append(roll.Path, contract.RollStep{Step: StepSoulGrade, Stream: gs.Audit(), Value: uint64(gi), PoolID: q.ID, Result: string(grade)})
	roll.Quality = grade
	return soul.GenerateRequest{
		GenEventID: gen, Species: pool[si].Species, Grade: grade, SoulRealm: rp.Realm,
		Source: sourceInfo(ev), Prior: roll.Path,
	}, true, nil
}

// Route kinds.
const (
	RouteEquipment = "EQUIPMENT"
	RouteSoul      = "SOUL"
)

// RouteOrigin is one monster and node that can yield a route.
type RouteOrigin struct {
	Monster    string
	Node       build.Node
	FieldEvent bool // the field-event version of the monster
}

type routeKey struct {
	kind     string
	template build.TemplateID
	set      build.SetID
	unique   build.UniqueID
	grade    build.Grade
	species  build.SpeciesID
}

// EnumerateSources returns every legal source route (P0-A11): for each
// configured monster and node of its range, fought manually, every grade
// with weight in its pool, every slot template, and the set and unique
// replacements its source may make; and every soul grade and species it may
// yield. Routes are sorted; each lists its monster IDs and origins.
func EnumerateSources(p Params) ([]SourceRoute, error) {
	acc := map[routeKey]*SourceRoute{}
	add := func(k routeKey, o RouteOrigin) {
		r, ok := acc[k]
		if !ok {
			r = &SourceRoute{Kind: k.kind, Template: k.template, SetID: k.set, UniqueID: k.unique, Grade: k.grade, Species: k.species}
			acc[k] = r
		}
		if !slices.Contains(r.Sources, o.Monster) {
			r.Sources = append(r.Sources, o.Monster)
		}
		r.Origins = append(r.Origins, o)
	}
	for _, m := range p.Monsters {
		tp, err := p.tier(m.Tier)
		if err != nil {
			return nil, err
		}
		versions := []bool{m.FieldEvent}
		if !m.FieldEvent && p.hasFieldVariant(m.ID) {
			versions = append(versions, true)
		}
		for _, fe := range versions {
			for n := m.NodeMin; n <= m.NodeMax; n++ {
				ev := DeathEvent{MonsterID: m.ID, Tier: m.Tier, Node: n, Region: m.Region, CaveTier: m.CaveTier, MapID: m.MapID, FieldEvent: fe, Eligible: 1}
				if err := p.enumerateDeath(ev, tp, RouteOrigin{Monster: m.ID, Node: n, FieldEvent: fe}, add); err != nil {
					return nil, err
				}
			}
		}
	}
	out := make([]SourceRoute, 0, len(acc))
	for _, r := range acc {
		slices.Sort(r.Sources)
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b SourceRoute) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Template, b.Template), cmp.Compare(a.Grade, b.Grade),
			cmp.Compare(a.SetID, b.SetID), cmp.Compare(a.UniqueID, b.UniqueID), cmp.Compare(a.Species, b.Species))
	})
	return out, nil
}

// enumerateDeath adds the equipment and soul routes of one death snapshot.
func (p Params) enumerateDeath(ev DeathEvent, tp TierProfile, o RouteOrigin, add func(routeKey, RouteOrigin)) error {
	if tp.EquipRolls > 0 && tp.EquipChance > 0 {
		if err := p.enumerateEquipment(ev, o, add); err != nil {
			return err
		}
	}
	if tp.SoulRolls > 0 && tp.SoulChance > 0 && !p.soulsBlocked(ev) {
		return p.enumerateSouls(ev, o, add)
	}
	return nil
}

func (p Params) enumerateEquipment(ev DeathEvent, o RouteOrigin, add func(routeKey, RouteOrigin)) error {
	rp, err := p.realm(ev.Node)
	if err != nil {
		return err
	}
	dist, err := GradePool(p, ev)
	if err != nil {
		return err
	}
	maxLevel := int(ev.Node) * p.LevelsPerNode
	for gi, w := range dist.Weights {
		if w == 0 {
			continue
		}
		g := p.Grades[gi]
		for _, sw := range p.Slots {
			if sw.Weight == 0 {
				continue
			}
			classes := []build.ClassID{""}
			if sw.Slot == p.WeaponSlot {
				classes = p.Classes
			}
			for _, c := range classes {
				tmpl, ok := p.template(rp.Realm, sw.Slot, c)
				if !ok {
					continue
				}
				add(routeKey{kind: RouteEquipment, template: tmpl, grade: g}, o)
				if !p.replaceEligible(ev, gi) || maxLevel < p.Replace.SetLevelMin {
					continue
				}
				if p.Replace.SetChance > 0 {
					for _, id := range p.sourceSets(ev) {
						if d, ok := p.set(id); ok && slices.Contains(d.Slots, sw.Slot) && (sw.Slot != p.WeaponSlot || d.Class == c) {
							add(routeKey{kind: RouteEquipment, template: tmpl, grade: g, set: id}, o)
						}
					}
				}
				if p.Replace.UniqueChance > 0 && maxLevel >= p.Replace.UniqueLevelMin {
					for _, id := range p.sourceUniques(ev) {
						if u, ok := p.unique(id); ok && u.Slot == sw.Slot && (sw.Slot != p.WeaponSlot || u.Class == c) {
							add(routeKey{kind: RouteEquipment, template: tmpl, grade: g, unique: id}, o)
						}
					}
				}
			}
		}
	}
	return nil
}

func (p Params) enumerateSouls(ev DeathEvent, o RouteOrigin, add func(routeKey, RouteOrigin)) error {
	q, err := p.soulPool(ev)
	if err != nil {
		return err
	}
	species, err := SpeciesPool(p, ev)
	if err != nil {
		return err
	}
	for gi, w := range q.Weights {
		if w == 0 {
			continue
		}
		for _, s := range species {
			if s.Weight > 0 {
				add(routeKey{kind: RouteSoul, grade: p.Grades[gi], species: s.Species}, o)
			}
		}
	}
	return nil
}
