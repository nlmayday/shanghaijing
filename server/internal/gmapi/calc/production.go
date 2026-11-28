package calc

import (
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// microScale is the _micro scale of gm_calc_types.proto (1000000 = 1).
const microScale = 1_000_000

type prodCtx struct {
	p    forge.Params
	req  *pb.CalcProductionCostRequest
	resp *pb.CalcProductionCostResponse
}

// calcProductionCost turns CalcProductionCost into forge cost and process
// calls (02_requirements/22 §2–§7); it computes nothing itself.
func calcProductionCost(c *call, req *pb.CalcProductionCostRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Forge); err != nil {
		return nil, unbound(bind.Forge, err)
	}
	h := prodCtx{p: env.Bundle.Forge.Params, req: req, resp: &pb.CalcProductionCostResponse{Op: req.GetOp(), Allowed: true}}
	if req.GetOp() == pb.ProductionOp_PRODUCTION_OP_INHERIT {
		return h.inherit()
	}
	node := build.Node(req.GetNode())
	realm, ok := realmOfNode(h.p, node)
	if !ok {
		return nil, invalid("node outside the realm table", "node")
	}
	h.resp.MaterialId, h.resp.RealmRadicand = string(realm.Material), int32(realm.Radicand)
	slots, err := h.slots()
	if err != nil {
		return nil, err
	}
	for _, s := range slots {
		if err := h.line(node, s); err != nil {
			return nil, err
		}
	}
	if req.GetOp() == pb.ProductionOp_PRODUCTION_OP_CRAFT {
		if err := h.craftOutcome(node); err != nil {
			return nil, err
		}
	}
	return h.resp, nil
}

func realmOfNode(p forge.Params, n build.Node) (forge.RealmRow, bool) {
	for _, nr := range p.Nodes {
		if nr.Node != n {
			continue
		}
		for _, r := range p.Realms {
			if r.Realm == nr.Realm {
				return r, true
			}
		}
	}
	return forge.RealmRow{}, false
}

func (h prodCtx) slots() ([]build.SlotID, error) {
	if len(h.req.GetSlotIds()) == 0 {
		out := make([]build.SlotID, 0, len(h.p.Slots))
		for _, s := range h.p.Slots {
			out = append(out, s.Slot)
		}
		return out, nil
	}
	var out []build.SlotID
	for _, id := range h.req.GetSlotIds() {
		found := false
		for _, s := range h.p.Slots {
			found = found || string(s.Slot) == id
		}
		if !found {
			return nil, invalid("unknown slot "+id, "slot_ids")
		}
		out = append(out, build.SlotID(id))
	}
	return out, nil
}

func (h prodCtx) add(slot build.SlotID, level int, c forge.LevelCost) {
	h.resp.Lines = append(h.resp.Lines, &pb.CostLine{SlotId: string(slot), Level: int32(level), MaterialAmount: c.Materials,
		SpiritStoneBaseAmount: c.StoneBase, SpiritStoneAmount: c.Stone})
	h.resp.MaterialAmount += c.Materials
	h.resp.SpiritStoneBaseAmount += c.StoneBase
	h.resp.SpiritStoneAmount += c.Stone
}

func (h prodCtx) line(node build.Node, slot build.SlotID) error {
	switch h.req.GetOp() {
	case pb.ProductionOp_PRODUCTION_OP_ENHANCE:
		from, to := int(h.req.GetFromLevel()), int(h.req.GetToLevel())
		if from < 0 || to <= from || to > len(h.p.Levels) {
			return invalid("enhance needs 0 ≤ from_level < to_level ≤ the top level", "from_level", "to_level")
		}
		for lv := from + 1; lv <= to; lv++ {
			c, err := forge.EnhanceCost(h.p, node, slot, lv)
			if err != nil {
				return fromRules(err)
			}
			h.add(slot, lv, c)
		}
	case pb.ProductionOp_PRODUCTION_OP_CRAFT:
		c, err := forge.CraftCost(h.p, node, slot)
		if err != nil {
			return fromRules(err)
		}
		h.add(slot, 0, c)
	case pb.ProductionOp_PRODUCTION_OP_REFORGE:
		c, err := forge.ReforgeCost(h.p, node, slot)
		if err != nil {
			return fromRules(err)
		}
		h.add(slot, 0, c)
	case pb.ProductionOp_PRODUCTION_OP_SALVAGE:
		y, err := forge.SalvageYield(h.p, node, slot, build.Grade(h.req.GetQualityId()))
		if err != nil {
			return invalid(err.Error(), "quality_id")
		}
		h.add(slot, 0, forge.LevelCost{Materials: y})
	default:
		return invalid("op must be ENHANCE, CRAFT, REFORGE, SALVAGE or INHERIT", "op")
	}
	return nil
}

// craftOutcome reads the recipe of the input grade: the product sits at the
// lowest input node (here the request's node) with the recipe's grade odds.
func (h prodCtx) craftOutcome(node build.Node) error {
	g := h.req.GetQualityId()
	for _, r := range h.p.Craft.Recipes {
		if string(r.Input) != g {
			continue
		}
		var total uint64
		for _, o := range r.Output {
			total += o.Weight
		}
		out := &pb.CraftOutcome{OutputNode: int32(node)}
		for _, o := range r.Output {
			prob, err := num.MulDiv(int64(o.Weight), microScale, int64(total), num.Floor)
			if err != nil {
				return internalErr(err.Error())
			}
			out.OutputQualities = append(out.OutputQualities, &pb.QualityProbability{QualityId: string(o.Grade), ProbabilityMicro: prob})
		}
		h.resp.Craft = out
		return nil
	}
	h.resp.Allowed, h.resp.RejectReason = false, pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_QUALITY_NOT_ALLOWED
	return nil
}

// inherit runs forge.Inherit on a source enhanced from +0 to its level with
// its own realm's material and a target at its level, offering enough
// operation material.
func (h prodCtx) inherit() (proto.Message, error) {
	in := h.req.GetInherit()
	srcRealm, ok1 := realmOfNode(h.p, build.Node(in.GetSourceNode()))
	dstRealm, ok2 := realmOfNode(h.p, build.Node(in.GetTargetNode()))
	if !ok1 || !ok2 {
		return nil, invalid("source and target nodes must be in the realm table", "inherit.source_node", "inherit.target_node")
	}
	srcLv, dstLv := int(in.GetSourceEnhanceLevel()), int(in.GetTargetEnhanceLevel())
	if srcLv < 1 || srcLv > len(h.p.Levels) || dstLv < 0 || dstLv > len(h.p.Levels) {
		return nil, invalid("enhance levels out of range", "inherit.source_enhance_level", "inherit.target_enhance_level")
	}
	src := build.EquipmentInstance{Node: build.Node(in.GetSourceNode()), Slot: build.SlotID(in.GetSourceSlotId()), EnhanceLevel: srcLv}
	invest, err := forge.EnhanceRange(h.p, src.Node, src.Slot, 0, srcLv)
	if err != nil {
		return nil, fromRules(err, "inherit.source_slot_id")
	}
	src.EnhanceBatches = []build.EnhanceBatch{{MaterialID: srcRealm.Material, Qty: invest.Materials}}
	dst := build.EquipmentInstance{Node: build.Node(in.GetTargetNode()), Slot: build.SlotID(in.GetTargetSlotId()), EnhanceLevel: dstLv}
	op, err := forge.InheritCost(h.p, dst.Node, dst.Slot)
	if err != nil {
		return nil, fromRules(err, "inherit.target_slot_id")
	}
	res, err := forge.Inherit(h.p, forge.InheritInput{Source: src, Target: dst,
		Supply: []forge.MaterialAmount{{Material: dstRealm.Material, Qty: op.Materials}}})
	if err != nil {
		return nil, fromRules(err)
	}
	h.resp.MaterialId, h.resp.RealmRadicand = string(dstRealm.Material), int32(dstRealm.Radicand)
	if res.RejectReason != "" {
		h.resp.Allowed, h.resp.RejectReason = false, inheritReject(res.RejectReason)
		return h.resp, nil
	}
	h.add(dst.Slot, 0, op)
	ret, err := forge.Retention(h.p, srcRealm.Realm, dstRealm.Realm)
	if err != nil {
		return nil, fromRules(err)
	}
	eq := invest.Materials * srcRealm.Equivalent
	moved, err := forge.InheritTransfer(h.p, srcRealm.Realm, dstRealm.Realm, eq)
	if err != nil {
		return nil, fromRules(err)
	}
	out := res.Outputs[1]
	h.resp.Inherit = &pb.InheritOutcome{RetentionBps: int32(ret), SourceEquivalentAmount: eq, TransferredEquivalentAmount: moved * dstRealm.Equivalent,
		SourceLevelAfter: int32(res.Outputs[0].EnhanceLevel), TargetLevelAfter: int32(out.EnhanceLevel), SurplusEquivalentAmount: out.EnhanceSurplus}
	return h.resp, nil
}

func inheritReject(r string) pb.ProductionRejectReason {
	switch r {
	case forge.RejectDownward:
		return pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_INHERIT_TARGET_REALM_LOWER
	case forge.RejectSlot:
		return pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_SLOT_MISMATCH
	}
	return pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_INPUT_NOT_ELIGIBLE
}
