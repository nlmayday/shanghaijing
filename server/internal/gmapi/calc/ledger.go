package calc

import (
	"errors"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

var ledgerResources = map[string]pb.LedgerResource{
	sim.ResStone:       pb.LedgerResource_LEDGER_RESOURCE_SPIRIT_STONE,
	sim.ResCultivation: pb.LedgerResource_LEDGER_RESOURCE_CULTIVATION,
	sim.ResMaterial:    pb.LedgerResource_LEDGER_RESOURCE_MATERIAL,
	sim.ResEquipment:   pb.LedgerResource_LEDGER_RESOURCE_EQUIPMENT,
}

var ledgerUnits = map[string]pb.LedgerUnit{
	sim.UnitR:       pb.LedgerUnit_LEDGER_UNIT_R,
	sim.UnitS:       pb.LedgerUnit_LEDGER_UNIT_S,
	sim.UnitPortion: pb.LedgerUnit_LEDGER_UNIT_PORTION,
	sim.UnitPiece:   pb.LedgerUnit_LEDGER_UNIT_PIECE,
}

// calcRewardLedger lists the budget accounts of a realm per effective hour
// (00 §3–§3.4) through sim.LedgerLines (econ.Ledger); the quest sub-accounts
// use Config.QuestOccupancy when given (econ.QuestOccupancy). No reward bundle or
// quest content is configured yet, so the used value of an account is its
// expected value where the design gives one and 0 otherwise. The equipment
// component and BUD-COMP have no cap (DEC-2026-085, 087).
func calcRewardLedger(c *call, req *pb.CalcRewardLedgerRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Econ); err != nil {
		return nil, unbound(bind.Econ, err)
	}
	in := sim.LedgerInput{Params: env.Bundle.Econ.Params, Occupancy: c.srv.occupancy}
	if env.Snapshot != nil {
		if in.Notes, err = bind.BudgetNotes(env.Snapshot); err != nil {
			return nil, unbound(bind.Econ, err)
		}
	}
	lines, rep, err := sim.LedgerLines(in, build.RealmID(req.GetRealmId()))
	if errors.Is(err, econ.ErrUnknown) {
		return nil, invalid("unknown realm "+req.GetRealmId(), "realm_id")
	}
	if err != nil {
		return nil, fromRules(err, "realm_id")
	}
	resp := &pb.CalcRewardLedgerResponse{RealmId: string(rep.Realm), RealmRadicand: int32(rep.Radicand)}
	for _, l := range lines {
		resp.Lines = append(resp.Lines, &pb.LedgerLine{AccountId: l.Account, ParentAccountId: l.Parent,
			Resource: ledgerResources[l.Resource], Unit: ledgerUnits[l.Unit],
			CapMicro: l.CapMicro, UsedMicro: l.UsedMicro, HeadroomMicro: l.CapMicro - l.UsedMicro, WithinCap: l.Within(),
			CapAbsoluteMicro: l.CapAbsMicro, UsedAbsoluteMicro: l.UsedAbsMicro,
			Uncapped: l.Uncapped, OutsideNaturalBudget: l.OutsideNatural})
	}
	return resp, nil
}
