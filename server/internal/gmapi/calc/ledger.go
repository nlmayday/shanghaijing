package calc

import (
	"errors"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// stoneTotalID is the parent of the five spirit-stone source lines (00 §3).
const stoneTotalID = "STONE-SOURCES"

// Micro units per stored unit: r and portions are stored in milli (1/1000),
// cultivation shares in basis points.
const (
	microPerMilli = microScale / 1000
)

var (
	resStone = pb.LedgerResource_LEDGER_RESOURCE_SPIRIT_STONE
	resCult  = pb.LedgerResource_LEDGER_RESOURCE_CULTIVATION
	resMat   = pb.LedgerResource_LEDGER_RESOURCE_MATERIAL
)

// calcRewardLedger lists the budget accounts of a realm per effective hour
// (00 §3–§3.4) from econ.Ledger. No reward bundle is configured yet, so the
// used value of an account is its expected value where the design gives
// one and 0 otherwise. Accounts without a cap (BUD-COMP, every equipment
// cap; DEC-2026-085) have no line: LedgerResource has no equipment entry.
func calcRewardLedger(c *call, req *pb.CalcRewardLedgerRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Econ); err != nil {
		return nil, unbound(bind.Econ, err)
	}
	p := env.Bundle.Econ.Params
	rep, err := econ.Ledger(p, build.RealmID(req.GetRealmId()))
	if errors.Is(err, econ.ErrUnknown) {
		return nil, invalid("unknown realm "+req.GetRealmId(), "realm_id")
	}
	if err != nil {
		return nil, fromRules(err, "realm_id")
	}
	b := ledgerBuilder{p: p, realm: rep.Realm, rad: rep.Radicand}
	b.stoneSources(rep)
	if err := b.cultivation(); err != nil {
		return nil, err
	}
	b.budgets()
	b.questSubs(rep)
	if env.Snapshot != nil {
		notes, err := bind.BudgetNotes(env.Snapshot)
		if err != nil {
			return nil, unbound(bind.Econ, err)
		}
		b.unmodelled(notes)
	}
	if b.err != nil {
		return nil, fromRules(b.err)
	}
	return &pb.CalcRewardLedgerResponse{RealmId: string(rep.Realm), RealmRadicand: int32(rep.Radicand), Lines: b.lines}, nil
}

type ledgerBuilder struct {
	p     econ.Params
	realm build.RealmID
	rad   num.RealmRadicand
	lines []*pb.LedgerLine
	err   error
}

// add appends a line; capAbs and usedAbs are absolute amounts in micro.
func (b *ledgerBuilder) add(id, parent string, res pb.LedgerResource, unit pb.LedgerUnit, capM, usedM, capAbs, usedAbs int64) {
	b.lines = append(b.lines, &pb.LedgerLine{AccountId: id, ParentAccountId: parent, Resource: res, Unit: unit,
		CapMicro: capM, UsedMicro: usedM, HeadroomMicro: capM - usedM, WithinCap: usedM <= capM,
		CapAbsoluteMicro: capAbs, UsedAbsoluteMicro: usedAbs})
}

// stone adds a spirit-stone line in r units; the absolute amount is
// floor(x × r) through the realm radicand.
func (b *ledgerBuilder) stone(id, parent string, capR, usedR int64) {
	capAbs, err1 := b.rad.Scale(capR*microScale, num.Floor)
	usedAbs, err2 := b.rad.Scale(usedR*microScale, num.Floor)
	if b.err == nil {
		b.err = errors.Join(err1, err2)
	}
	b.add(id, parent, resStone, pb.LedgerUnit_LEDGER_UNIT_R, capR*microScale, usedR*microScale, capAbs, usedAbs)
}

func (b *ledgerBuilder) material(id, parent string, capMilli, usedMilli int64) {
	b.add(id, parent, resMat, pb.LedgerUnit_LEDGER_UNIT_PORTION, capMilli*microPerMilli, usedMilli*microPerMilli, capMilli*microPerMilli, usedMilli*microPerMilli)
}

func (b *ledgerBuilder) stoneSources(rep econ.LedgerReport) {
	for _, s := range rep.Sources {
		b.stone(s.ID, stoneTotalID, s.CapR, s.ExpectedR)
	}
	b.stone(stoneTotalID, "", rep.StoneCapR, rep.StoneExpectedR)
}

func (b *ledgerBuilder) cultivation() error {
	var std int64
	for _, r := range b.p.Realms {
		if r.Realm == b.realm {
			std = r.StdCultivationPerHour
		}
	}
	for _, a := range b.p.CultAccounts {
		if a.Independent {
			continue
		}
		capAbs, err := num.MulDiv(std*int64(a.Cap), microScale, num.BPSScale, num.Floor)
		if err != nil {
			return fromRules(err)
		}
		usedAbs, err := num.MulDiv(std*int64(a.Expected), microScale, num.BPSScale, num.Floor)
		if err != nil {
			return fromRules(err)
		}
		b.add(string(a.ID), "", resCult, pb.LedgerUnit_LEDGER_UNIT_S, int64(a.Cap)*microPerBPS, int64(a.Expected)*microPerBPS, capAbs, usedAbs)
	}
	return nil
}

func (b *ledgerBuilder) budgets() {
	for _, a := range b.p.Budgets {
		b.stone(string(a.ID), "", a.StoneCapR, 0)
		if a.MaterialCapMilli > 0 {
			b.material(string(a.ID), "", a.MaterialCapMilli, 0)
		}
	}
	b.material("MATERIAL-POOL", "", b.p.MaterialPoolCapMilli, 0)
}

func (b *ledgerBuilder) questSubs(rep econ.LedgerReport) {
	parent := string(b.p.QuestBudget)
	for _, s := range rep.QuestSubs {
		b.stone(string(s.ID), parent, s.StoneR, 0)
		b.add(string(s.ID), parent, resCult, pb.LedgerUnit_LEDGER_UNIT_S, int64(s.Cult)*microPerBPS, 0, 0, 0)
		b.material(string(s.ID), parent, s.MaterialMilli, 0)
	}
	b.material(parent, "", rep.QuestTotal.MaterialMilli, 0)
}

// unmodelled adds the capped accounts econ.Params does not model
// (BUD-ACHIEVE: 0 spirit stone, 0 material; DEC-2026-085).
func (b *ledgerBuilder) unmodelled(notes []bind.BudgetNote) {
	for _, n := range notes {
		if !n.Natural || b.modelled(n.ID) {
			continue
		}
		if n.StoneCapSet {
			b.stone(n.ID, n.ResourceBudget, n.StoneCapR, 0)
		}
		if n.MaterialCapSet {
			b.material(n.ID, n.ResourceBudget, n.MaterialCapMilli, 0)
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
