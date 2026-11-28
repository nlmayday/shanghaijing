package forge

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RejectSlot refuses an inherit between different slots.
const RejectSlot = "INHERIT_SLOT_MISMATCH"

// InheritParams are inherit_rules (02_requirements/22 §3).
type InheritParams struct {
	Retention   []num.BPS // by realm gap 0, 1, 2…; the last entry covers larger gaps
	OpBase      int64     // operation base (6)
	OpRefAttack int64     // operation reference attack (60)
	OpGold      int64     // spirit stone per operation material (50)
	OpMin       int64     // at least this many operation materials
}

func (ip InheritParams) validate(Params) error {
	if len(ip.Retention) == 0 || ip.OpBase <= 0 || ip.OpRefAttack <= 0 || ip.OpGold <= 0 || ip.OpMin < 0 {
		return invalid("inherit parameters incomplete")
	}
	for i, r := range ip.Retention {
		if r <= 0 || r > num.BPSScale || (i > 0 && r > ip.Retention[i-1]) {
			return invalid("inherit retention %d", r)
		}
	}
	return nil
}

func (p Params) realmOfMaterialID(m build.MaterialID) (RealmRow, error) {
	for _, r := range p.Realms {
		if r.Material == m {
			return r, nil
		}
	}
	return RealmRow{}, fmt.Errorf("%w: material %q", ErrUnknown, m)
}

// Retention returns the share of investment kept when inheriting from realm
// src to realm dst, refusing a lower target realm (DEC-2026-020).
func Retention(p Params, src, dst build.RealmID) (num.BPS, error) {
	s, err := p.realm(src)
	if err != nil {
		return 0, err
	}
	d, err := p.realm(dst)
	if err != nil {
		return 0, err
	}
	gap := d.Order - s.Order
	if gap < 0 {
		return 0, fmt.Errorf("%w: inherit from %s down to %s", ErrBadInput, src, dst)
	}
	r := p.Inherit.Retention
	return r[min(gap, len(r)-1)], nil
}

// InheritTransfer folds base equivalents from realm src into target-realm
// materials: floor(equivalents × retention / target equivalent)
// (02_requirements/00 §8).
func InheritTransfer(p Params, src, dst build.RealmID, baseEquivalent int64) (int64, error) {
	ret, err := Retention(p, src, dst)
	if err != nil {
		return 0, err
	}
	d, err := p.realm(dst)
	if err != nil {
		return 0, err
	}
	return num.MulDiv(baseEquivalent, int64(ret), num.BPSScale*d.Equivalent, num.Floor)
}

// InheritCost is the operation cost at the target: M = max(min, ceil(base ×
// slot weight × sqrt(A_target / ref))), stone = ceil(gold × r_target × M).
func InheritCost(p Params, node build.Node, slot build.SlotID) (LevelCost, error) {
	ip := p.Inherit
	n, err := p.node(node)
	if err != nil {
		return LevelCost{}, err
	}
	r, err := p.realm(n.Realm)
	if err != nil {
		return LevelCost{}, err
	}
	w, err := p.slotWeight(slot)
	if err != nil {
		return LevelCost{}, err
	}
	m, err := num.MulSqrtRatio(ip.OpBase*int64(w), num.BPSScale, n.Attack, ip.OpRefAttack, num.Ceil)
	if err != nil {
		return LevelCost{}, fmt.Errorf("forge: inherit materials: %w", err)
	}
	m = max(m, ip.OpMin)
	base, err := num.SafeMul(m, ip.OpGold)
	if err != nil {
		return LevelCost{}, err
	}
	stone, err := r.Radicand.Scale(base, num.Ceil)
	return LevelCost{Materials: m, StoneBase: base, Stone: stone}, err
}

// investment sums an instance's batches in base equivalents and reports
// whether any batch is bound.
func (p Params) investment(inst build.EquipmentInstance) (int64, bool, error) {
	var e int64
	bound := false
	for _, b := range inst.EnhanceBatches {
		r, err := p.realmOfMaterialID(b.MaterialID)
		if err != nil {
			return 0, false, err
		}
		if e, err = num.SafeAdd(e, b.Qty*r.Equivalent); err != nil {
			return 0, false, err
		}
		bound = bound || b.Bound
	}
	return e, bound, nil
}

// Inherit moves all of the source's enhancement investment to the target:
// base equivalents × retention, floored into target materials, fill the
// target's own cost sequence from its current level; what cannot fill the
// next level stays as target surplus. The source drops to +0 with no
// batches. A lower target realm is refused with nothing changed or charged
// (02_requirements/07 §12; 22 §3; DEC-2026-020).
func Inherit(p Params, in InheritInput) (ProcessResult, error) {
	res := ProcessResult{FormulaVersion: p.FormulaVersion, ProcessType: ProcessInherit, RequestID: in.RequestID,
		Inputs: []build.EquipmentInstance{in.Source, in.Target}}
	src, dst := in.Source, in.Target
	if src.Slot != dst.Slot {
		res.RejectReason = RejectSlot
		return res, nil
	}
	sr, err := p.realmOfNode(src.Node)
	if err != nil {
		return ProcessResult{}, err
	}
	dr, err := p.realmOfNode(dst.Node)
	if err != nil {
		return ProcessResult{}, err
	}
	if dr.Order < sr.Order {
		res.RejectReason = RejectDownward
		return res, nil
	}
	eq, srcBound, err := p.investment(src)
	if err != nil {
		return ProcessResult{}, err
	}
	if eq == 0 {
		res.RejectReason = RejectNothing
		return res, nil
	}
	return p.inheritInto(res, in, sr, dr, eq, srcBound)
}

func (p Params) inheritInto(res ProcessResult, in InheritInput, sr, dr RealmRow, eq int64, srcBound bool) (ProcessResult, error) {
	src, dst := in.Source, in.Target
	op, err := InheritCost(p, dst.Node, dst.Slot)
	if err != nil {
		return ProcessResult{}, err
	}
	opBatches, reason := take(append([]MaterialAmount(nil), in.Supply...), dr.Material, op.Materials)
	if reason != "" {
		res.RejectReason = reason
		return res, nil
	}
	moved, err := InheritTransfer(p, sr.Realm, dr.Realm, eq)
	if err != nil {
		return ProcessResult{}, err
	}
	opBound := false
	for _, b := range opBatches {
		opBound = opBound || b.Bound
		res.Costs.Materials = append(res.Costs.Materials, MaterialAmount{Material: b.MaterialID, Qty: b.Qty, Binding: b.Bound})
	}
	res.Costs.SpiritStone = op.Stone
	out, err := p.fillTarget(dst, dr, moved, PropagateBinding(srcBound))
	if err != nil {
		return ProcessResult{}, err
	}
	out.Binding = PropagateBinding(dst.Binding, srcBound, opBound)
	newSrc := src
	newSrc.EnhanceLevel, newSrc.EnhanceBatches, newSrc.EnhanceSurplus = 0, nil, 0
	res.Outputs = []build.EquipmentInstance{newSrc, out}
	return res, nil
}

// fillTarget adds moved target materials (plus the target's surplus) to the
// target's levels in its own cost sequence; the rest becomes surplus in base
// equivalents.
func (p Params) fillTarget(dst build.EquipmentInstance, dr RealmRow, moved int64, bound bool) (build.EquipmentInstance, error) {
	avail := moved + dst.EnhanceSurplus/dr.Equivalent
	rest := dst.EnhanceSurplus % dr.Equivalent
	level := dst.EnhanceLevel
	for level < p.maxLevel() {
		c, err := EnhanceCost(p, dst.Node, dst.Slot, level+1)
		if err != nil {
			return build.EquipmentInstance{}, err
		}
		if avail < c.Materials {
			break
		}
		avail -= c.Materials
		level++
	}
	out := dst
	out.EnhanceLevel = level
	out.EnhanceBatches = append(append([]build.EnhanceBatch(nil), dst.EnhanceBatches...),
		build.EnhanceBatch{MaterialID: dr.Material, Qty: moved, Bound: bound})
	out.EnhanceSurplus = avail*dr.Equivalent + rest
	return out, nil
}
