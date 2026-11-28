package sim

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Micro is the _micro scale of the workbench protocol (1000000 = 1).
const Micro = 1_000_000

const (
	microPerMilli = Micro / 1000
	microPerBPS   = Micro / num.BPSScale
	minutesPerHr  = 60
)

// Ledger resources and units (gm_calc_sim.proto LedgerResource, LedgerUnit).
const (
	ResStone       = "SPIRIT_STONE"
	ResCultivation = "CULTIVATION"
	ResMaterial    = "MATERIAL"
	ResEquipment   = "EQUIPMENT"

	UnitR       = "R"
	UnitS       = "S"
	UnitPortion = "PORTION"
	UnitPiece   = "PIECE"
)

// Ledger account IDs the report adds: the parent of the five spirit-stone
// sources, the shared material pool and the R_i equipment component.
const (
	StoneTotalID   = "STONE-SOURCES"
	MaterialPoolID = "MATERIAL-POOL"
	EquipmentID    = "R-EQUIPMENT"
)

// LedgerLine is one account or sub-account per effective hour (00 §3–§3.4).
// Amounts are micro units of Unit; the absolute amounts are spirit stone,
// cultivation points or material portions.
type LedgerLine struct {
	Account, Parent string
	Resource, Unit  string
	CapMicro        int64
	UsedMicro       int64
	CapAbsMicro     int64
	UsedAbsMicro    int64
	// Uncapped: the design sets no cap (the equipment component, BUD-COMP).
	Uncapped bool
	// OutsideNatural: not counted in the natural budget (BUD-COMP, 00 §3.2).
	OutsideNatural bool
	// Over is set by the formula library's own check (quest occupancy).
	Over bool
}

// Within reports whether the line stays under its cap.
func (l LedgerLine) Within() bool {
	return l.Uncapped || (!l.Over && l.UsedMicro <= l.CapMicro)
}

// LedgerInput is what the reward ledger reads: the bound economy
// parameters, the budget accounts of ECO-REWARD-LEDGER-V1 and, while quest
// content is not entered (P2, P7), the quest content items per realm.
type LedgerInput struct {
	Params    econ.Params
	Notes     []bind.BudgetNote
	Occupancy map[build.RealmID][]econ.ContentItem
}

// LedgerLines lists the accounts of one realm from econ.Ledger and
// econ.QuestOccupancy.
func LedgerLines(in LedgerInput, realm build.RealmID) ([]LedgerLine, econ.LedgerReport, error) {
	rep, err := econ.Ledger(in.Params, realm)
	if err != nil {
		return nil, rep, err
	}
	b := ledgerBuilder{p: in.Params, rep: rep}
	if items, ok := in.Occupancy[realm]; ok {
		occ, err := econ.QuestOccupancy(in.Params, realm, items)
		if err != nil {
			return nil, rep, err
		}
		b.occ = &occ
	}
	b.stoneSources()
	b.cultivation()
	b.budgets()
	b.questSubs()
	b.notes(in.Notes)
	b.equipment()
	return b.lines, rep, b.err
}

type ledgerBuilder struct {
	p     econ.Params
	rep   econ.LedgerReport
	occ   *econ.Occupancy
	lines []LedgerLine
	err   error
}

func (b *ledgerBuilder) fail(err error) {
	if b.err == nil && err != nil {
		b.err = err
	}
}

func (b *ledgerBuilder) add(l LedgerLine) { b.lines = append(b.lines, l) }

// stone adds a spirit-stone line in r micro units; the absolute amount is
// floor(x × r) through the realm radicand.
func (b *ledgerBuilder) stone(id, parent string, capM, usedM int64) *LedgerLine {
	capAbs, err1 := b.rep.Radicand.Scale(capM, num.Floor)
	usedAbs, err2 := b.rep.Radicand.Scale(usedM, num.Floor)
	b.fail(errors.Join(err1, err2))
	b.add(LedgerLine{Account: id, Parent: parent, Resource: ResStone, Unit: UnitR, CapMicro: capM, UsedMicro: usedM, CapAbsMicro: capAbs, UsedAbsMicro: usedAbs})
	return &b.lines[len(b.lines)-1]
}

func (b *ledgerBuilder) material(id, parent string, capM, usedM int64) *LedgerLine {
	b.add(LedgerLine{Account: id, Parent: parent, Resource: ResMaterial, Unit: UnitPortion, CapMicro: capM, UsedMicro: usedM, CapAbsMicro: capM, UsedAbsMicro: usedM})
	return &b.lines[len(b.lines)-1]
}

func (b *ledgerBuilder) cult(id, parent string, capM, usedM int64) *LedgerLine {
	std := b.std()
	capAbs, err1 := num.MulDiv(std, capM, 1, num.Floor)
	usedAbs, err2 := num.MulDiv(std, usedM, 1, num.Floor)
	b.fail(errors.Join(err1, err2))
	b.add(LedgerLine{Account: id, Parent: parent, Resource: ResCultivation, Unit: UnitS, CapMicro: capM, UsedMicro: usedM, CapAbsMicro: capAbs, UsedAbsMicro: usedAbs})
	return &b.lines[len(b.lines)-1]
}

func (b *ledgerBuilder) std() int64 {
	for _, r := range b.p.Realms {
		if r.Realm == b.rep.Realm {
			return r.StdCultivationPerHour
		}
	}
	return 0
}

func (b *ledgerBuilder) stoneSources() {
	for _, s := range b.rep.Sources {
		b.stone(s.ID, StoneTotalID, s.CapR*Micro, s.ExpectedR*Micro)
	}
	b.stone(StoneTotalID, "", b.rep.StoneCapR*Micro, b.rep.StoneExpectedR*Micro)
}

func (b *ledgerBuilder) cultivation() {
	for _, a := range b.p.CultAccounts {
		if !a.Independent {
			b.cult(string(a.ID), "", int64(a.Cap)*microPerBPS, int64(a.Expected)*microPerBPS)
		}
	}
}

// budgets adds the modelled budget accounts; the quest budget's use is the
// quest occupancy total when content items are given, 0 otherwise.
func (b *ledgerBuilder) budgets() {
	for _, a := range b.p.Budgets {
		var used econ.RateView
		if a.ID == b.p.QuestBudget && b.occ != nil {
			used = b.occ.Total
		}
		b.stone(string(a.ID), "", a.StoneCapR*Micro, toMicro(used.StoneR))
		if a.MaterialCapMilli > 0 {
			b.material(string(a.ID), "", a.MaterialCapMilli*microPerMilli, toMicro(used.Material))
		}
	}
	b.material(MaterialPoolID, "", b.p.MaterialPoolCapMilli*microPerMilli, 0)
}

func (b *ledgerBuilder) questSubs() {
	parent := string(b.p.QuestBudget)
	for _, s := range b.rep.QuestSubs {
		var used econ.RateView
		over := false
		if b.occ != nil {
			used = b.occ.Subs[s.ID]
			over = violates(b.occ.Violations, string(s.ID))
		}
		b.stone(string(s.ID), parent, s.StoneR*Micro, toMicro(used.StoneR)).Over = over
		b.cult(string(s.ID), parent, int64(s.Cult)*microPerBPS, toMicro(used.CultS)).Over = over
		b.material(string(s.ID), parent, s.MaterialMilli*microPerMilli, toMicro(used.Material)).Over = over
	}
	var used econ.RateView
	if b.occ != nil {
		used = b.occ.Total
	}
	b.cult(parent, "", int64(b.rep.QuestTotal.Cult)*microPerBPS, toMicro(used.CultS))
	b.material(parent, "", b.rep.QuestTotal.MaterialMilli*microPerMilli, toMicro(used.Material))
}

func violates(vs []string, id string) bool {
	for _, v := range vs {
		if strings.HasPrefix(v, id+" ") {
			return true
		}
	}
	return false
}

// notes adds the accounts econ.Params does not model: capped natural
// accounts (BUD-ACHIEVE: 0 spirit stone, 0 material) and the accounts
// outside the natural budget, which have no cap (BUD-COMP; DEC-2026-085).
func (b *ledgerBuilder) notes(notes []bind.BudgetNote) {
	for _, n := range notes {
		if b.modelled(n.ID) {
			continue
		}
		if !n.Natural {
			l := b.stone(n.ID, "", 0, 0)
			l.Uncapped, l.OutsideNatural = true, true
			continue
		}
		if n.StoneCapSet {
			b.stone(n.ID, n.ResourceBudget, n.StoneCapR*Micro, 0)
		}
		if n.MaterialCapSet {
			b.material(n.ID, n.ResourceBudget, n.MaterialCapMilli*microPerMilli, 0)
		}
	}
}

func (b *ledgerBuilder) modelled(id string) bool {
	for _, a := range b.p.Budgets {
		if string(a.ID) == id {
			return true
		}
	}
	return false
}

// equipment adds the R_i equipment component per effective hour (00 §3.1:
// expected pieces per vector, vectors per hour); no account caps it
// (DEC-2026-085).
func (b *ledgerBuilder) equipment() {
	rv, err := econ.StandardR(b.p, b.rep.Realm)
	if err != nil {
		b.fail(err)
		return
	}
	if b.p.RVector.Minutes <= 0 {
		b.fail(fmt.Errorf("sim: R vector minutes %d", b.p.RVector.Minutes))
		return
	}
	perHour, err := num.MulDiv(rv.Equipment*microPerMilli, minutesPerHr, b.p.RVector.Minutes, num.Floor)
	b.fail(err)
	b.add(LedgerLine{Account: EquipmentID, Resource: ResEquipment, Unit: UnitPiece, UsedMicro: perHour, UsedAbsMicro: perHour, Uncapped: true})
}

func toMicro(f float64) int64 { return int64(math.Round(f * Micro)) }
