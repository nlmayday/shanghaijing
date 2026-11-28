package econ

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// BandTarget is a graduation target counted from a realm (master table §5).
type BandTarget struct {
	Band build.Band
	From build.RealmID // G2 counts from jindan, G3 from entering huashen
	P50  int64         // milli-hours
}

// Redline is the allowed enhancement share of a band's P50 (master §9 item 4).
type Redline struct {
	Min, Max num.BPS
}

// Audit is one enhancement audit row (02_requirements/22 §2.1.1): the full
// set from level From to To at Node, minus the cross-realm inheritance of
// InheritNode's +0→InheritLevel when InheritNode is not zero.
type Audit struct {
	Band         build.Band
	Node         build.Node
	From, To     int
	InheritNode  build.Node
	InheritLevel int
}

// CycleParams are the cycle and supply parameters (master table §4, §5,
// §9, §10; 02_requirements/23 §7, §8). Durations are milli-hours.
type CycleParams struct {
	MaterialExpected     int64   // usable material per hour, expected
	MaterialConservative int64   // normal-monster material per hour
	StoneBudget          int64   // system stone per hour, in r units
	StonePerMaterial     int64   // enhancement stone per material, in r units
	EnhanceStoneShare    num.BPS // share of new stone enhancement may take
	Stays                map[build.RealmID]int64
	G1StayShare          num.BPS
	G1Min, G1Max         int64
	P90Factor            int64
	Targets              []BandTarget
	Redlines             map[build.Band]Redline
	Audits               []Audit
	KillsPerHour         int64
	EquipDraw            num.BPS // equipment success per kill
	SlotCount            int64
	ClassCount           int64
	BaoShare             num.BPS
	TargetProbability    num.BPS
}

const milliHours = 1000

// ForgeFlow returns F_G, the enhancement flow per hour used for cycles:
// min(expected material, stone share × stone budget ÷ stone per material),
// and the conservative value with normal-monster material (master §10).
func ForgeFlow(p Params) (int64, int64, error) {
	c := p.Cycle
	if c.StonePerMaterial <= 0 {
		return 0, 0, fmt.Errorf("%w: stone per material %d", ErrInvalidParams, c.StonePerMaterial)
	}
	stoneCap, err := num.MulDiv(c.StoneBudget, int64(c.EnhanceStoneShare), num.BPSScale*c.StonePerMaterial, num.Floor)
	if err != nil {
		return 0, 0, err
	}
	return min(c.MaterialExpected, stoneCap), min(c.MaterialConservative, stoneCap), nil
}

// SetTimes reports how long a full-set enhancement takes under each
// constraint.
type SetTimes struct {
	Materials                 int64
	Stone                     int64 // actual stone (× r)
	MaterialConservativeHours float64
	MaterialExpectedHours     float64
	StoneHours                float64
	Bottleneck                string // "STONE" or "MATERIAL"
}

func radicand(fp forge.Params, node build.Node) (float64, build.RealmID, error) {
	for _, n := range fp.Nodes {
		if n.Node != node {
			continue
		}
		for _, r := range fp.Realms {
			if r.Realm == n.Realm {
				return float64(r.Radicand), r.Realm, nil
			}
		}
	}
	return 0, "", fmt.Errorf("%w: realm of node %d", ErrUnknown, node)
}

// SetEnhanceTimes returns the hours of a full-set enhancement from level
// from to to at a node: materials at the conservative and expected flows,
// and stone at the enhancement share of the realm's stone budget (master
// §10; 02_requirements/22 §2.1.1). Reports use floats; costs stay integers.
func SetEnhanceTimes(p Params, fp forge.Params, node build.Node, from, to int) (SetTimes, error) {
	c := p.Cycle
	cost, err := forge.SetEnhanceCost(fp, node, from, to)
	if err != nil {
		return SetTimes{}, err
	}
	rad, _, err := radicand(fp, node)
	if err != nil {
		return SetTimes{}, err
	}
	stonePerHour := float64(c.StoneBudget) * math.Sqrt(rad) * c.EnhanceStoneShare.Float64()
	if c.MaterialConservative <= 0 || c.MaterialExpected <= 0 || stonePerHour <= 0 {
		return SetTimes{}, fmt.Errorf("%w: zero flow", ErrInvalidParams)
	}
	r := SetTimes{Materials: cost.Materials, Stone: cost.Stone,
		MaterialConservativeHours: float64(cost.Materials) / float64(c.MaterialConservative),
		MaterialExpectedHours:     float64(cost.Materials) / float64(c.MaterialExpected),
		StoneHours:                float64(cost.Stone) / stonePerHour, Bottleneck: "MATERIAL"}
	if r.StoneHours > r.MaterialExpectedHours {
		r.Bottleneck = "STONE"
	}
	return r, nil
}

// G1P50 is a quarter of the realm stay clamped to [G1Min, G1Max]
// (master §5).
func G1P50(p Params, realm build.RealmID) (int64, error) {
	c := p.Cycle
	stay, ok := c.Stays[realm]
	if !ok {
		return 0, fmt.Errorf("%w: stay of %q", ErrUnknown, realm)
	}
	q, err := c.G1StayShare.Apply(stay, num.Floor)
	if err != nil {
		return 0, err
	}
	return min(max(q, c.G1Min), c.G1Max), nil
}

// Target is one band's P50 and P90 (milli-hours).
type Target struct {
	Band     build.Band
	Realm    build.RealmID
	P50, P90 int64
}

// GraduationTargets lists G1 per realm and the G2 and G3 targets.
func GraduationTargets(p Params) ([]Target, error) {
	var out []Target
	for _, r := range p.Realms {
		g1, err := G1P50(p, r.Realm)
		if err != nil {
			return nil, err
		}
		out = append(out, Target{Band: build.BandG1, Realm: r.Realm, P50: g1, P90: g1 * p.Cycle.P90Factor})
	}
	for _, t := range p.Cycle.Targets {
		out = append(out, Target{Band: t.Band, Realm: t.From, P50: t.P50, P90: t.P50 * p.Cycle.P90Factor})
	}
	return out, nil
}

// ShareResult is one enhancement-share audit row (CBT-B07).
type ShareResult struct {
	Materials            int64
	P50Share             float64 // materials ÷ F_G ÷ P50
	P90ConservativeShare float64 // materials ÷ conservative flow ÷ P90
	Within               bool    // both inside the band's red line
}

// EnhanceShare computes an audit row of 02_requirements/22 §2.1.1 for a
// band and node and checks it against the red line of master §9 item 4.
func EnhanceShare(p Params, fp forge.Params, band build.Band, node build.Node) (ShareResult, error) {
	a, err := p.Cycle.audit(band, node)
	if err != nil {
		return ShareResult{}, err
	}
	mats, err := auditMaterials(fp, a)
	if err != nil {
		return ShareResult{}, err
	}
	p50, err := p.bandP50(fp, band, node)
	if err != nil {
		return ShareResult{}, err
	}
	flow, cons, err := ForgeFlow(p)
	if err != nil || flow <= 0 || cons <= 0 || p50 <= 0 {
		return ShareResult{}, fmt.Errorf("%w: flow %d/%d p50 %d (%v)", ErrInvalidParams, flow, cons, p50, err)
	}
	h50 := float64(p50) / milliHours
	r := ShareResult{Materials: mats, P50Share: float64(mats) / float64(flow) / h50,
		P90ConservativeShare: float64(mats) / float64(cons) / (h50 * float64(p.Cycle.P90Factor))}
	red := p.Cycle.Redlines[band]
	r.Within = r.P50Share >= red.Min.Float64() && r.P50Share <= red.Max.Float64() && r.P90ConservativeShare <= red.Max.Float64()
	return r, nil
}

func (c CycleParams) audit(band build.Band, node build.Node) (Audit, error) {
	for _, a := range c.Audits {
		if a.Band == band && a.Node == node {
			return a, nil
		}
	}
	return Audit{}, fmt.Errorf("%w: no audit row for %s at node %d", ErrUnknown, band, node)
}

// auditMaterials is the set cost minus the inherited materials.
func auditMaterials(fp forge.Params, a Audit) (int64, error) {
	cost, err := forge.SetEnhanceCost(fp, a.Node, a.From, a.To)
	if err != nil || a.InheritNode == 0 {
		return cost.Materials, err
	}
	src, err := forge.SetEnhanceCost(fp, a.InheritNode, 0, a.InheritLevel)
	if err != nil {
		return 0, err
	}
	_, srcRealm, err := radicand(fp, a.InheritNode)
	if err != nil {
		return 0, err
	}
	_, dstRealm, err := radicand(fp, a.Node)
	if err != nil {
		return 0, err
	}
	var eq int64
	for _, r := range fp.Realms {
		if r.Realm == srcRealm {
			eq = r.Equivalent
		}
	}
	offset, err := forge.InheritTransfer(fp, srcRealm, dstRealm, src.Materials*eq)
	return cost.Materials - offset, err
}

func (p Params) bandP50(fp forge.Params, band build.Band, node build.Node) (int64, error) {
	if band == build.BandG1 {
		_, realm, err := radicand(fp, node)
		if err != nil {
			return 0, err
		}
		return G1P50(p, realm)
	}
	for _, t := range p.Cycle.Targets {
		if t.Band == band {
			return t.P50, nil
		}
	}
	return 0, fmt.Errorf("%w: target of %s", ErrUnknown, band)
}

// Rates are expected pieces per hour from normal monsters (23 §7.1, §7.2).
type Rates struct {
	All, Slot, ClassWeapon, BaoSlot, BaoClassWeapon float64
}

// SupplyRates returns the per-hour supply of 23 §7.2.
func SupplyRates(p Params) (Rates, error) {
	c := p.Cycle
	if c.SlotCount <= 0 || c.ClassCount <= 0 {
		return Rates{}, fmt.Errorf("%w: slot or class count", ErrInvalidParams)
	}
	all := float64(c.KillsPerHour) * c.EquipDraw.Float64()
	slot := all / float64(c.SlotCount)
	weapon := slot / float64(c.ClassCount)
	return Rates{All: all, Slot: slot, ClassWeapon: weapon, BaoSlot: slot * c.BaoShare.Float64(), BaoClassWeapon: weapon * c.BaoShare.Float64()}, nil
}

// SupplyHours returns the hours to reach the target probability of at least
// one piece: −ln(1 − p) ÷ rate (23 §7.1).
func SupplyHours(p Params) (Rates, error) {
	r, err := SupplyRates(p)
	if err != nil {
		return Rates{}, err
	}
	k := -math.Log(1 - p.Cycle.TargetProbability.Float64())
	if r.BaoClassWeapon <= 0 {
		return Rates{}, fmt.Errorf("%w: zero supply", ErrInvalidParams)
	}
	return Rates{All: k / r.All, Slot: k / r.Slot, ClassWeapon: k / r.ClassWeapon, BaoSlot: k / r.BaoSlot, BaoClassWeapon: k / r.BaoClassWeapon}, nil
}
