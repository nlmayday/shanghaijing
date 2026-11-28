package loot

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Errors returned by loot.
var (
	ErrInvalidParams = errors.New("loot: invalid params")
	ErrInvalidEvent  = errors.New("loot: invalid death event")
)

// RNG_LOOT draw sequence layout (02_requirements/05 §3.3: seed =
// hash(death event, draw index)). Every decision has a fixed index, so one
// outcome never shifts another and retries replay exactly. Equipment draw k
// uses seqEquip + k×seqStride + step; soul draw k seqSoul + k×seqStride + step.
const (
	seqStride   = 100
	seqEquip    = 1_000
	seqSoul     = 100_000
	seqMaterial = 200_000
	seqStone    = 300_000
	seqEssence  = 400_000
)

// Pool IDs and roll step names recorded in DeathResult.Rolls.
const (
	PoolEquipment = "equipment_roll"
	PoolSoul      = "soul_roll"
	PoolMaterial  = "material_roll"
	PoolStone     = "spirit_stone_base"
	PoolEssence   = "cave_essence"

	StepSuccess = "LOOT_SUCCESS"
	StepBase    = "LOOT_STONE_BASE"
)

// TierProfile is one row of 02_requirements/10 §9 plus the cave essence of
// 02_requirements/11 §4 (loot_profiles).
type TierProfile struct {
	Tier           Tier
	EquipRolls     int
	EquipChance    num.BPS
	SoulRolls      int
	SoulChance     num.BPS
	MaterialRolls  int
	MaterialChance num.BPS
	MaterialQty    int64 // per successful material draw
	Multiplier     int64 // cultivation and spirit-stone tier coefficient
	EssenceChance  num.BPS
	EssenceQty     int64
	VendorDiscount int64 // stone base cut when this kill yields equipment (normal monsters)
	SharedPool     bool  // boss pools: draws never scale with participants
}

// RealmProfile maps a node range to its realm economy (00 §2; 11 §4).
type RealmProfile struct {
	Realm             build.RealmID
	NodeMin, NodeMax  build.Node
	Radicand          num.RealmRadicand // r = sqrt(radicand)
	NormalCultivation int64             // cultivation per normal kill
	Material          build.MaterialID  // same-realm crafting material; empty = none
}

// Params are the loot parameters (loot_profiles, quality_pools, luck rule,
// template pools, soul pools).
type Params struct {
	FormulaVersion string
	StoneBaseMin   int64 // normal spirit-stone base, uniform integer range
	StoneBaseMax   int64
	StoneMin       int64 // spirit stone at least this
	Tiers          []TierProfile
	Realms         []RealmProfile

	// Grade pools, luck, templates and replacement (P0-A10).
	Grades        []build.Grade // grade order of every pool's weights
	PoolTotal     uint64        // each pool's weights sum to this
	QualityPools  []QualityPool
	PoolSelect    []PoolRule
	TopGrades     []build.Grade // only manually fought TopGradeTiers roll these
	TopGradeTiers []Tier
	Luck          LuckRule
	LevelsPerNode int
	LevelWeights  []uint64
	Slots         []SlotWeight
	WeaponSlot    build.SlotID
	Classes       []build.ClassID
	Templates     []TemplateDef
	Replace       ReplaceRule
	Sets          []SetDef
	Uniques       []UniqueDef
	SetSources    []SetSource
	UniqueSources []UniqueSource

	// Soul pools, species and the monster table (P0-A11).
	SoulPoolTotal       uint64
	SoulQualityPools    []QualityPool
	SoulPoolSelect      []PoolRule
	Regions             []RegionSpecies
	RareSpeciesTiers    []Tier // may yield rare species (field events always may)
	InstanceNoSoulTiers []Tier // instance versions yield no natural soul
	Monsters            []MonsterDef
}

// Validate checks the parameters.
func (p Params) Validate() error {
	if p.FormulaVersion == "" || p.StoneBaseMin < 0 || p.StoneBaseMax < p.StoneBaseMin || p.StoneMin < 0 {
		return fmt.Errorf("%w: version or spirit-stone base", ErrInvalidParams)
	}
	for i, t := range p.Tiers {
		switch {
		case t.Tier == "":
			return fmt.Errorf("%w: tier without ID", ErrInvalidParams)
		case t.EquipRolls < 0 || t.SoulRolls < 0 || t.MaterialRolls < 0 || t.MaterialQty < 0 || t.Multiplier < 0 || t.EssenceQty < 0 || t.VendorDiscount < 0:
			return fmt.Errorf("%w: tier %s: negative count", ErrInvalidParams, t.Tier)
		case !t.EquipChance.IsProbability() || !t.SoulChance.IsProbability() || !t.MaterialChance.IsProbability() || !t.EssenceChance.IsProbability():
			return fmt.Errorf("%w: tier %s: chance outside 0–100%%", ErrInvalidParams, t.Tier)
		}
		for _, o := range p.Tiers[:i] {
			if o.Tier == t.Tier {
				return fmt.Errorf("%w: tier %s twice", ErrInvalidParams, t.Tier)
			}
		}
	}
	for i, r := range p.Realms {
		if !r.Radicand.Valid() || r.NodeMin < 1 || r.NodeMax < r.NodeMin || r.NormalCultivation < 0 {
			return fmt.Errorf("%w: realm %s", ErrInvalidParams, r.Realm)
		}
		for _, o := range p.Realms[:i] {
			if r.NodeMin <= o.NodeMax && o.NodeMin <= r.NodeMax {
				return fmt.Errorf("%w: realms %s and %s overlap", ErrInvalidParams, o.Realm, r.Realm)
			}
		}
	}
	return p.validateExtensions()
}

func (p Params) tier(t Tier) (TierProfile, error) {
	for _, x := range p.Tiers {
		if x.Tier == t {
			return x, nil
		}
	}
	return TierProfile{}, fmt.Errorf("%w: unknown tier %q", ErrInvalidEvent, t)
}

// realm returns the realm of a monster node (the monster's, never the killer's).
func (p Params) realm(n build.Node) (RealmProfile, error) {
	for _, r := range p.Realms {
		if n >= r.NodeMin && n <= r.NodeMax {
			return r, nil
		}
	}
	return RealmProfile{}, fmt.Errorf("%w: node %d in no realm", ErrInvalidEvent, n)
}

// stone is 11 §4: max(min, floor(base × r × multiplier)).
func (p Params) stone(base int64, r RealmProfile, mult int64) (int64, error) {
	v, err := r.Radicand.Scale(max(base, 0)*mult, num.Floor)
	if err != nil {
		return 0, err
	}
	return max(v, p.StoneMin), nil
}

// chance draws one success roll on RNG_LOOT and records it.
func chance(s contract.Streams, ev DeathEvent, seq uint64, pool string, ordinal int, c num.BPS, rolls *[]Roll) bool {
	st := s.Loot(ev.EventID, seq)
	v := st.Uint64N(num.BPSScale)
	ok := v < uint64(c)
	result := ""
	if ok {
		result = "SUCCESS"
	}
	*rolls = append(*rolls, Roll{
		PoolID: pool, Ordinal: ordinal, EligibleRule: string(ev.Tier), LuckValue: ev.Luck, RollValue: v,
		Path: []contract.RollStep{{Step: StepSuccess, Stream: st.Audit(), Value: v, PoolID: pool, Result: result}},
	})
	return ok
}

// sourceInfo is the source of every instance generated by a death.
func sourceInfo(ev DeathEvent) build.SourceInfo {
	return build.SourceInfo{Type: build.SourceType(ev.Tier), Class: build.SourceClassNatural, Region: ev.Region}
}

// ResolveDeath resolves one death up to the generation handoff
// (02_requirements/10 §8–§9; 11 §4): equipment, soul and material draws,
// cultivation, spirit stone and cave essence. Equipment and soul draws that
// succeed become generation requests, each taking the next pre-allocated
// generation event ID. Boss draws come from a shared pool and do not grow
// with participants. Without an eligible participant nothing drops.
func ResolveDeath(p Params, ev DeathEvent, s contract.Streams) (DeathResult, error) {
	tp, err := p.tier(ev.Tier)
	if err != nil {
		return DeathResult{}, err
	}
	rp, err := p.realm(ev.Node)
	if err != nil {
		return DeathResult{}, err
	}
	out := DeathResult{FormulaVersion: p.FormulaVersion, DeathEventID: ev.EventID}
	if ev.Eligible < 1 {
		return out, nil
	}
	nextGen := 0
	takeGen := func() (uint64, error) {
		if nextGen >= len(ev.GenEventIDs) {
			return 0, fmt.Errorf("%w: %d generation event IDs, more draws succeeded", ErrInvalidEvent, len(ev.GenEventIDs))
		}
		nextGen++
		return ev.GenEventIDs[nextGen-1], nil
	}
	for k := range tp.EquipRolls {
		seq := uint64(seqEquip + k*seqStride)
		if !chance(s, ev, seq, PoolEquipment, k, tp.EquipChance, &out.Rolls) {
			continue
		}
		gen, err := takeGen()
		if err != nil {
			return DeathResult{}, err
		}
		req, ok, err := p.equipmentRequest(ev, rp, gen, seq, s, &out.Rolls[len(out.Rolls)-1])
		if err != nil {
			return DeathResult{}, err
		}
		if ok {
			out.Equipment = append(out.Equipment, req)
		}
	}
	soulRolls := tp.SoulRolls
	if p.soulsBlocked(ev) {
		soulRolls = 0
	}
	for k := range soulRolls {
		seq := uint64(seqSoul + k*seqStride)
		if !chance(s, ev, seq, PoolSoul, k, tp.SoulChance, &out.Rolls) {
			continue
		}
		gen, err := takeGen()
		if err != nil {
			return DeathResult{}, err
		}
		req, ok, err := p.soulRequest(ev, rp, gen, seq, s, &out.Rolls[len(out.Rolls)-1])
		if err != nil {
			return DeathResult{}, err
		}
		if ok {
			out.Souls = append(out.Souls, req)
		}
	}
	var mat int64
	for k := range tp.MaterialRolls {
		if chance(s, ev, uint64(seqMaterial+k), PoolMaterial, k, tp.MaterialChance, &out.Rolls) {
			mat += tp.MaterialQty
		}
	}
	if mat > 0 && rp.Material != "" {
		out.Materials = []MaterialGrant{{Material: rp.Material, Qty: mat}}
	}
	out.Cultivation = rp.NormalCultivation * tp.Multiplier
	if out.SpiritStone, err = p.rollStone(ev, tp, rp, len(out.Equipment) > 0, s, &out.Rolls); err != nil {
		return DeathResult{}, err
	}
	if ev.EssenceEligible && chance(s, ev, seqEssence, PoolEssence, 0, tp.EssenceChance, &out.Rolls) {
		out.Essence = tp.EssenceQty
	}
	return out, nil
}

// rollStone draws the uniform base and applies the vendor discount when this
// kill yielded equipment.
func (p Params) rollStone(ev DeathEvent, tp TierProfile, rp RealmProfile, equipped bool, s contract.Streams, rolls *[]Roll) (int64, error) {
	st := s.Loot(ev.EventID, seqStone)
	base := p.StoneBaseMin + int64(st.Uint64N(uint64(p.StoneBaseMax-p.StoneBaseMin+1)))
	*rolls = append(*rolls, Roll{
		PoolID: PoolStone, EligibleRule: string(ev.Tier), LuckValue: ev.Luck, RollValue: uint64(base),
		Path: []contract.RollStep{{Step: StepBase, Stream: st.Audit(), Value: uint64(base), PoolID: PoolStone, Result: strconv.FormatInt(base, 10)}},
	})
	if equipped {
		base -= tp.VendorDiscount
	}
	return p.stone(base, rp, tp.Multiplier)
}

// Expectation is the analytic expectation of a number of identical kills.
type Expectation struct {
	Cultivation float64
	Equipment   float64
	Material    float64
	SpiritStone float64
	Souls       float64
}

// ExpectedYield returns the exact expectation of kills deaths of one tier at
// one node (00 §11 "150 杀手算"): the spirit stone is averaged over the
// uniform base and the equipment-yield discount, with every floor applied.
func ExpectedYield(p Params, tier Tier, node build.Node, kills int64) (Expectation, error) {
	tp, err := p.tier(tier)
	if err != nil {
		return Expectation{}, err
	}
	rp, err := p.realm(node)
	if err != nil {
		return Expectation{}, err
	}
	k := float64(kills)
	pe := 1 - pow(1-tp.EquipChance.Float64(), tp.EquipRolls) // P(at least one equipment)
	var stone float64
	n := p.StoneBaseMax - p.StoneBaseMin + 1
	for b := p.StoneBaseMin; b <= p.StoneBaseMax; b++ {
		full, err := p.stone(b, rp, tp.Multiplier)
		if err != nil {
			return Expectation{}, err
		}
		cut, err := p.stone(b-tp.VendorDiscount, rp, tp.Multiplier)
		if err != nil {
			return Expectation{}, err
		}
		stone += num.MulF(1-pe, float64(full)) + num.MulF(pe, float64(cut))
	}
	return Expectation{
		Cultivation: k * float64(rp.NormalCultivation*tp.Multiplier),
		Equipment:   k * float64(tp.EquipRolls) * tp.EquipChance.Float64(),
		Material:    k * float64(tp.MaterialRolls) * tp.MaterialChance.Float64() * float64(tp.MaterialQty),
		Souls:       k * float64(tp.SoulRolls) * tp.SoulChance.Float64(),
		SpiritStone: k * stone / float64(n),
	}, nil
}

func pow(x float64, n int) float64 {
	out := 1.0
	for range n {
		out = num.MulF(out, x)
	}
	return out
}
