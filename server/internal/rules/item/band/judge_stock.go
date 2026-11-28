package band

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// AptitudeFloors are a band's distinct aptitude floors, ascending: the
// stock's aptitude levels (level i+1 = aptitude at least floors[i]).
func AptitudeFloors(other, key num.BPS) []num.BPS {
	var out []num.BPS
	for _, t := range []num.BPS{other, key} {
		if t > 0 && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out
}

// FloorLevel is the stock level a floor asks for (0 = none).
func FloorLevel(floors []num.BPS, t num.BPS) int8 {
	return int8(slices.Index(floors, t) + 1)
}

// stockLayout is the item parameters' slots and sets as a stock layout.
func (p Params) stockLayout(levels int) Layout {
	lay := Layout{Slots: len(p.Item.Slots), Levels: levels, Filler: true}
	for _, s := range p.Item.Sets {
		sh := SetShape{TopLast: s.TopRealm != ""}
		for _, slot := range s.Slots {
			if i := p.slotIndex(slot); i >= 0 {
				sh.Members |= 1 << i
			}
		}
		for _, th := range s.Thresholds {
			sh.Thresholds = append(sh.Thresholds, th.Pieces)
		}
		slices.Sort(sh.Thresholds)
		lay.Sets = append(lay.Sets, sh)
	}
	return lay
}

func (p Params) slotIndex(slot build.SlotID) int {
	return slices.IndexFunc(p.Item.Slots, func(s item.SlotRow) bool { return s.Slot == slot })
}

// bandStock is a loadout's pieces in a stock for one band rule, with the
// rule's requirement; keyOnly and otherOnly requirements split the
// aptitude floors into Judge's two conditions.
type bandStock struct {
	stock                   *Stock
	req, keyOnly, otherOnly Requirement
}

func (p Params) loadoutStock(r BandRule, lo build.Loadout, f facts) (bandStock, error) {
	floors := AptitudeFloors(r.OtherApt, r.KeyApt)
	lay := p.stockLayout(len(floors))
	st, err := NewStock(lay)
	if err != nil {
		return bandStock{}, err
	}
	req := Requirement{Combos: r.SetCombos, MinReal: r.MinSetPieces, Grades: r.GradeSlots.Count, Qualified: r.Qualified}
	keyOnly, otherOnly := req, req
	for i, s := range p.Item.Slots {
		if slices.Contains(p.KeySlots, s.Slot) {
			req.Level[i] = FloorLevel(floors, r.KeyApt)
			keyOnly.Level[i] = req.Level[i]
		} else {
			req.Level[i] = FloorLevel(floors, r.OtherApt)
			otherOnly.Level[i] = req.Level[i]
		}
	}
	if err := req.Validate(lay); err != nil {
		return bandStock{}, err
	}
	for k, e := range lo.Equipment {
		it, err := p.stockItem(r, lo.Manual, e, f, floors)
		if err != nil {
			return bandStock{}, err
		}
		it.Ref = int32(k)
		st.Add(it)
	}
	return bandStock{stock: st, req: req, keyOnly: keyOnly, otherOnly: otherOnly}, nil
}

// stockItem describes one piece: a set piece meets every aptitude floor
// (DEC-2026-093); a loose piece may stand in for the sets it is
// equivalent for.
func (p Params) stockItem(r BandRule, manual build.ManualID, e build.EquipmentInstance, f facts, floors []num.BPS) (Item, error) {
	it := Item{Slot: p.slotIndex(e.Slot), Set: -1}
	for _, t := range floors {
		if e.Aptitude >= t {
			it.Level++
		}
	}
	if e.SetID != "" {
		it.Level = len(floors)
	}
	it.Grade = r.GradeSlots.Count > 0 && p.gradeOrder(e.Grade) >= p.gradeOrder(r.GradeSlots.Grade)
	for _, a := range e.Affixes {
		if slices.Contains(p.Qualified[manual], a.AffixID) {
			it.Qualified++
		}
	}
	for si, s := range p.Item.Sets {
		if e.SetID == s.Set && slices.Contains(s.Slots, e.Slot) {
			it.Set = si
		}
		if s.TopRealm == "" || f.realms[e.Slot] == p.realmOrder(s.TopRealm) {
			it.Top |= 1 << si
		}
		eq, err := Equivalent(p, e, s.Set)
		if err != nil {
			return Item{}, err
		}
		if eq {
			it.Equiv |= 1 << si
		}
	}
	return it, nil
}
