package forge

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// RNG_GEN steps of a reforge event.
const (
	GenStepReforgeFamily uint64 = 1
	GenStepReforgeTier   uint64 = 2
)

// reforgeTargetOK checks attempts, pending result and the lock position;
// it returns the 1-based position to reroll.
func (p Params) reforgeTargetOK(t build.EquipmentInstance, lock int) (int, bool) {
	if t.ReforgeCount >= p.Craft.ReforgeMax || t.ReforgePending != nil || t.Locked || len(t.Affixes) == 0 {
		return 0, false
	}
	if t.ReforgeSlot != 0 {
		return t.ReforgeSlot, t.ReforgeSlot <= len(t.Affixes)
	}
	return lock, lock >= 1 && lock <= len(t.Affixes)
}

// sacrificeOK applies 02_requirements/22 §5: base pieces need the same slot
// and realm and a grade at most one below; set and unique targets need the
// same template; teaching gear never qualifies.
func (p Params) sacrificeOK(t, s build.EquipmentInstance) bool {
	if s.ProgressionEntitlement != "" || s.Slot != t.Slot || s.Locked || s.ReforgePending != nil {
		return false
	}
	tr, err1 := p.realmOfNode(t.Node)
	sr, err2 := p.realmOfNode(s.Node)
	if err1 != nil || err2 != nil || tr.Realm != sr.Realm {
		return false
	}
	if t.SetID != "" || t.UniqueID != "" {
		return s.TemplateID == t.TemplateID && s.SetID == t.SetID && s.UniqueID == t.UniqueID
	}
	tg, err1 := p.Craft.grade(t.Grade)
	sg, err2 := p.Craft.grade(s.Grade)
	return err1 == nil && err2 == nil && sg.Order >= tg.Order-1
}

// Reforge rerolls the locked affix position from the piece's legal pool
// (AFFIX-ROLL-V1 family and tier weights) into a pending result; it never
// raises affix count, grade or aptitude. The first reforge locks the
// position; at most ReforgeMax attempts; sacrifice, materials and spirit
// stone are spent whatever the player later chooses, but only after the new
// affix has passed the budget recheck: a reroll that fits at no tier is
// refused with nothing spent (DEC-2026-079). Any bound sacrifice or
// material binds the target (02_requirements/07 §13; 22 §5).
func Reforge(p Params, ip item.Params, in ReforgeInput, s contract.Streams) (ProcessResult, error) {
	t := in.Target
	res := ProcessResult{FormulaVersion: p.FormulaVersion, ProcessType: ProcessReforge, RequestID: in.RequestID,
		Inputs: []build.EquipmentInstance{t, in.Sacrifice}}
	pos, ok := p.reforgeTargetOK(t, in.LockSlot)
	if !ok {
		res.RejectReason = RejectReforge
		return res, nil
	}
	if !p.sacrificeOK(t, in.Sacrifice) {
		res.RejectReason = RejectSacrifice
		return res, nil
	}
	cost, err := ReforgeCost(p, t.Node, t.Slot)
	if err != nil {
		return ProcessResult{}, err
	}
	r, err := p.realmOfNode(t.Node)
	if err != nil {
		return ProcessResult{}, err
	}
	// The budget is checked before anything is spent (DEC-2026-079).
	pending, steps, err := rerollPosition(ip, t, pos-1, in.GenEventID, s)
	if err != nil {
		return ProcessResult{}, err
	}
	if pending == nil {
		res.RejectReason, res.RNGProof = RejectReforgeBudget, steps
		return res, nil
	}
	batches, reason := take(append([]MaterialAmount(nil), in.Supply...), r.Material, cost.Materials)
	if reason != "" {
		res.RejectReason = reason
		return res, nil
	}
	out := t
	out.ReforgeSlot, out.ReforgeCount, out.ReforgePending = pos, t.ReforgeCount+1, pending
	out.Binding = PropagateBinding(t.Binding, in.Sacrifice.Binding)
	for _, b := range batches {
		out.Binding = PropagateBinding(out.Binding, b.Bound)
	}
	res.Outputs, res.RNGProof = []build.EquipmentInstance{out}, steps
	res.Costs = Costs{Materials: amounts(batches), SpiritStone: cost.Stone}
	return res, nil
}

// rerollPosition draws a new family and tier for affix k, then lowers the
// tier until the piece fits its budget; if even the lowest tier does not
// fit it returns nil pending affixes and the reforge is refused
// (DEC-2026-079).
func rerollPosition(ip item.Params, t build.EquipmentInstance, k int, ev uint64, s contract.Streams) ([]build.Affix, []contract.RollStep, error) {
	var others []build.AffixID
	for i, a := range t.Affixes {
		if i != k {
			others = append(others, a.AffixID)
		}
	}
	cands := legalFamilies(ip, t.Slot, others)
	ones := make([]uint64, len(cands))
	for i := range ones {
		ones[i] = 1
	}
	fi, fstep, err := pickWeighted(s.Gen(ev, GenStepReforgeFamily), StepReforgeAffix, string(t.Slot), ones,
		func(i int) string { return string(cands[i]) })
	if err != nil {
		return nil, nil, err
	}
	tiers := ip.Roll.Tier[t.Grade]
	ti, tstep, err := pickWeighted(s.Gen(ev, GenStepReforgeTier), StepReforgeTier, string(t.Grade), tiers,
		func(i int) string { return fmt.Sprintf("T%d", i+1) })
	if err != nil {
		return nil, nil, err
	}
	pending, err := fitReroll(ip, t, k, cands[fi], ti+1)
	return pending, []contract.RollStep{fstep, tstep}, err
}

func fitReroll(ip item.Params, t build.EquipmentInstance, k int, fam build.AffixID, tier int) ([]build.Affix, error) {
	tiers := ip.Roll.Tier[t.Grade]
	for ; tier >= 1; tier-- {
		if tiers[tier-1] == 0 {
			break
		}
		v, err := item.AffixValue(ip, fam, tier, t.Node)
		if err != nil {
			return nil, err
		}
		pending := slices.Clone(t.Affixes)
		pending[k] = build.Affix{AffixID: fam, Tier: tier, Value: v}
		probe := t
		probe.Affixes = pending
		rc, err := item.Recheck(ip, probe)
		if err != nil {
			return nil, err
		}
		if rc.Fits {
			return pending, nil
		}
	}
	return nil, nil
}

// legalFamilies is the slot pool minus chosen families and families an
// exclusion group forbids next to them (02_requirements/07 §7.1).
func legalFamilies(ip item.Params, slot build.SlotID, chosen []build.AffixID) []build.AffixID {
	var out []build.AffixID
	for _, id := range ip.Roll.Pools[slot] {
		if !slices.Contains(chosen, id) && !excludedBy(ip, slot, chosen, id) {
			out = append(out, id)
		}
	}
	return out
}

func excludedBy(ip item.Params, slot build.SlotID, chosen []build.AffixID, id build.AffixID) bool {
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
