package loot

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// assembler turns one DeathResult into the plan's grants, drops and audit
// rows (CONTRACT.md §4 step 5).
type assembler struct {
	p    Planner
	prof Profile
	d    Death
	plan *lootplan.Plan
	res  rloot.DeathResult
	// shared is the boss shared pool (CONTRIBUTION), nil for first hit.
	shared *sharedPool
	// equip counts the equipment requests already turned into drops.
	equip int
	// material is the merged material drop, nil without one; materialStep
	// its recipient draw (shared pools only).
	material     *lootplan.Drop
	materialStep *contract.RollStep
}

func (a *assembler) assemble(res rloot.DeathResult) error {
	a.res = res
	a.shared = sharedPoolOf(a.plan.Attribution)
	if res.Essence > 0 {
		return fmt.Errorf("%w: cave essence", ErrUnsupported)
	}
	if err := a.grants(); err != nil {
		return err
	}
	if len(res.Materials) > 0 {
		if err := a.materialDrop(res.Materials); err != nil {
			return err
		}
	}
	for _, r := range res.Rolls {
		audit, err := a.audit(r)
		if err != nil {
			return err
		}
		a.plan.Rolls = append(a.plan.Rolls, audit)
	}
	if a.equip != len(res.Equipment) {
		return fmt.Errorf("loot: %d equipment requests, %d matched draws", len(res.Equipment), a.equip)
	}
	if a.material != nil {
		a.plan.Drops = append(a.plan.Drops, *a.material)
	}
	return nil
}

// recipient is the character the death's yields go to (FIRST_HIT owner);
// 0 for a shared pool, whose recipients are per drop.
func (a *assembler) recipient() int64 {
	if o := a.plan.Attribution.Owner; o.Kind == lootplan.OwnerCharacter {
		return o.CharacterID
	}
	return 0
}

func (a *assembler) grants() error {
	if len(a.plan.Attribution.Eligible) == 0 {
		return nil // nobody eligible: only the death is recorded
	}
	if a.shared != nil {
		gs, err := a.shared.grants(a.p.rules.Currency, a.res.SpiritStone, a.res.Cultivation)
		a.plan.Grants = gs
		return err
	}
	c := a.recipient()
	if c == 0 {
		return fmt.Errorf("%w: owner %+v", ErrUnsupported, a.plan.Attribution.Owner)
	}
	a.plan.Grants = []lootplan.Grant{{CharacterID: c, CurrencyID: a.p.rules.Currency,
		SpiritStone: a.res.SpiritStone, Cultivation: a.res.Cultivation}}
	return nil
}

// dropOwner draws the owner of the drop seeded at seq from the shared pool,
// or returns the first-hit owner (no draw).
func (a *assembler) dropOwner(seq uint64) (lootplan.Owner, *contract.RollStep, error) {
	if a.shared == nil {
		return a.plan.Attribution.Owner, nil, nil
	}
	c, step, err := a.shared.pick(a.p.streams, a.d.Death, seq)
	if err != nil {
		return lootplan.Owner{}, nil, err
	}
	return characterOwner(c), &step, nil
}

// withStep returns r with step appended to a copy of its path.
func withStep(r rloot.Roll, step *contract.RollStep) rloot.Roll {
	if step != nil {
		r.Path = append(slices.Clone(r.Path), *step)
	}
	return r
}

// audit is one draw's audit row; a successful equipment draw with a
// candidate becomes its drop here, in draw order.
func (a *assembler) audit(r rloot.Roll) (lootplan.RollAudit, error) {
	out := lootplan.RollAudit{Roll: r, RecipientCharacterID: a.recipient()}
	ord := uint64(r.Ordinal)
	switch r.PoolID {
	case rloot.PoolEquipment:
		out.Kind, out.DrawSeq = lootplan.RollEquipment, rloot.SeqEquipment+ord*rloot.SeqStride
		if r.ResultTemplate == "" {
			return out, nil // failed, or no legal candidate: empty, no fallback
		}
		own, step, err := a.dropOwner(out.DrawSeq + rloot.SeqRecipientStep)
		if err != nil {
			return out, err
		}
		d, err := a.equipmentDrop(out.DrawSeq, own)
		if err != nil {
			return out, err
		}
		a.plan.Drops = append(a.plan.Drops, d)
		out.Roll, out.DropID, out.ResultItemID = withStep(r, step), d.DropID, d.Item.ID
		out.RecipientCharacterID = own.CharacterID
	case rloot.PoolSoul:
		out.Kind, out.DrawSeq = lootplan.RollSoul, rloot.SeqSoul+ord*rloot.SeqStride // reserved: no instance in P2
	case rloot.PoolMaterial:
		out.Kind, out.DrawSeq = lootplan.RollMaterial, rloot.SeqMaterial+ord
		if a.material != nil && succeeded(r) {
			out.DropID, out.ResultItemID = a.material.DropID, a.material.Item.ID
			out.Roll, out.RecipientCharacterID = withStep(r, a.materialStep), a.material.Owner.CharacterID
		}
	case rloot.PoolStone:
		out.Kind, out.DrawSeq = lootplan.RollSpiritStone, rloot.SeqSpiritStone
	default:
		return out, fmt.Errorf("%w: draw pool %s", ErrUnsupported, r.PoolID)
	}
	return out, nil
}

// succeeded reports a success draw that hit (rules/loot records a non-empty
// result on its success step).
func succeeded(r rloot.Roll) bool { return len(r.Path) > 0 && r.Path[0].Result != "" }

// drop is the ground drop shell of slot i of the pre-taken IDs, owned by
// own (protected from the death when owned).
func (a *assembler) drop(i int, kind lootplan.RollKind, seq uint64, ttl int64, own lootplan.Owner) lootplan.Drop {
	d := a.d
	dropID, itemID := d.DropIDs[i], d.ItemIDs[i]
	var protected int64
	if own.Kind != lootplan.OwnerNone {
		protected = d.KilledAtUnixMs + a.prof.ProtectionMs
	}
	return lootplan.Drop{DropID: dropID, DrawSeq: seq, Kind: kind,
		Item: instance.Item{ID: itemID, Binding: instance.Unbound, RootEventID: d.Death.RootEvent(),
			Source: instance.Source{Class: string(build.SourceClassNatural), EventID: d.Death.String(),
				MapID: d.Source.MapID, Region: d.Source.Region, MonsterTemplateID: d.Source.MonsterTemplateID},
			Place: instance.AtRef(instance.LocGround, dropID, 0)},
		PosXMM: d.Source.PosXMM, PosYMM: d.Source.PosYMM, Owner: own,
		ProtectedUntilUnixMs: protected, ExpiresAtUnixMs: d.KilledAtUnixMs + ttl}
}

// materialDrop merges every successful material draw into one stack at the
// material range base (CONTRACT.md §2), in the last pre-taken ID slot. A
// shared pool draws the stack's recipient at SeqMaterialRecipient.
func (a *assembler) materialDrop(ms []rloot.MaterialGrant) error {
	rules := a.p.rules
	tpl := string(ms[0].Material)
	own, step, err := a.dropOwner(rloot.SeqMaterialRecipient)
	if err != nil {
		return err
	}
	d := a.drop(len(a.d.DropIDs)-1, lootplan.RollMaterial, rloot.SeqMaterial,
		rules.GroundTTL.Of(lootplan.RollMaterial, rules.Categories[tpl]), own)
	var qty int64
	bound := false
	for _, m := range ms {
		qty += m.Qty
		bound = bound || m.Binding
	}
	d.Item.Kind, d.Item.TemplateID, d.Item.Amount = instance.KindStack, tpl, qty
	if bound {
		d.Item.Binding = instance.BoundToCharacter
		d.Item.BoundOwnerID = own.CharacterID
	}
	d.HighValue = rules.HighValue(d)
	a.material, a.materialStep = &d, step
	return nil
}
