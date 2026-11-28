package calc

import (
	"fmt"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// milliToMicro converts BudgetRecheck's thousandths of an EPU to _micro.
const milliToMicro = 1000

// generateEquipment turns GenerateEquipment into item.Generate with RNG_GEN
// seeded from ctx.seed (02_requirements/07 §15).
func generateEquipment(c *call, req *pb.GenerateEquipmentRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Item); err != nil {
		return nil, unbound(bind.Item, err)
	}
	if req.AptitudeMicro != nil || len(req.GetForcedAffixes()) > 0 {
		return nil, notImplemented("固定资质与强制词条：rules/item 的生成入口不接受，需公式库提供构造接口")
	}
	p := env.Bundle.Item.Params
	tpl, level, err := pickTemplate(p, req)
	if err != nil {
		return nil, err
	}
	res, err := item.Generate(p, item.GenerateRequest{GenEventID: c.seed, Template: tpl.Template, Slot: tpl.Slot, ItemLevel: level,
		Grade: build.Grade(req.GetQualityId()), SetID: build.SetID(req.GetSetId()), UniqueID: build.UniqueID(req.GetUniqueId()),
		AptitudeScheme: bind.SchemeNatural}, contract.PlatformStreams{})
	if err != nil {
		return nil, fromRules(err, "template_id", "quality_id", "set_id", "unique_id")
	}
	return equipmentResponse(p, res, c.seed)
}

// pickTemplate resolves the template: the requested one, or the template of
// the node's realm for the slot (and class for class weapons). Item level 0
// means the node's first level.
func pickTemplate(p item.Params, req *pb.GenerateEquipmentRequest) (item.TemplateRow, int, error) {
	node := build.Node(req.GetNode())
	var realm build.RealmID
	for _, a := range p.Anchors {
		if a.Node == node {
			realm = a.Realm
		}
	}
	if realm == "" {
		return item.TemplateRow{}, 0, invalid("node outside the realm table", "node")
	}
	level := int(req.GetItemLevel())
	if level == 0 {
		level = (int(node)-1)*p.LevelsPerNode + 1
	}
	if n, err := item.NodeOfLevel(p, level); err != nil || n != node {
		return item.TemplateRow{}, 0, invalid("item_level is not a level of node", "item_level")
	}
	for _, t := range p.Templates {
		switch {
		case req.GetTemplateId() != "":
			if string(t.Template) != req.GetTemplateId() {
				continue
			}
			if t.Realm != realm {
				return item.TemplateRow{}, 0, invalid(fmt.Sprintf("template %s is a %s template, node %d is %s", t.Template, t.Realm, node, realm), "template_id")
			}
		case t.Realm != realm || string(t.Slot) != req.GetSlotId():
			continue
		case len(t.Classes) > 0 && !slices.Contains(t.Classes, build.ClassID(req.GetClassId())):
			continue
		}
		return t, level, nil
	}
	return item.TemplateRow{}, 0, invalid("no template for the slot, class and node", "slot_id", "class_id", "template_id")
}

func equipmentResponse(p item.Params, res item.GenerateResult, seed uint64) (*pb.GenerateEquipmentResponse, error) {
	inst := res.Instance
	stats, err := item.BaseStats(p, inst.TemplateID, inst.ItemLevel, inst.Grade, inst.Aptitude)
	if err != nil {
		return nil, fromRules(err)
	}
	band := ""
	for _, b := range p.AptitudeBands {
		if inst.Aptitude >= b.Min && inst.Aptitude <= b.Max {
			band = b.Band
		}
	}
	it := &pb.EquipmentPreview{TemplateId: string(inst.TemplateID), ItemLevel: int32(inst.ItemLevel), Node: int32(inst.Node), SlotId: string(inst.Slot),
		QualityId: string(inst.Grade), AptitudeMicro: int64(inst.Aptitude) * microPerBPS, AptitudeBandId: band,
		BaseStats: []*pb.StatValue{{StatId: "ATK_AVG", Value: stats.Attack}, {StatId: "HP_MAX", Value: stats.HP}, {StatId: "DEF", Value: stats.Defense}},
		SetId:     string(inst.SetID), UniqueId: string(inst.UniqueID), BaseShareBps: int32(inst.BaseShare)}
	for _, af := range inst.Affixes {
		cost, err := item.AffixCost(p, af, inst.Node)
		if err != nil {
			return nil, fromRules(err)
		}
		micro, err := cost.MulInt(microScale).Round(num.Floor)
		if err != nil {
			return nil, internalErr(err.Error())
		}
		it.Affixes = append(it.Affixes, &pb.AffixRoll{AffixId: string(af.AffixID), Tier: int32(af.Tier), Value: af.Value, EpuMicro: micro})
	}
	b := res.Budget
	resp := &pb.GenerateEquipmentResponse{Item: it, RuleVersion: res.FormulaVersion, SeedBranch: fmt.Sprintf("RNG_GEN/%d", seed),
		OverBudgetHandled: len(b.Actions) > 0,
		Budget: &pb.EquipmentBudget{NaturalBudgetEpuMicro: b.Natural * milliToMicro, BaseEpuMicro: b.Base * milliToMicro, AffixEpuMicro: b.Affix * milliToMicro,
			ReserveEpuMicro: b.Reserved * milliToMicro, TotalEpuMicro: (b.Base + b.Affix + b.Reserved) * milliToMicro, WithinBudget: b.Fits}}
	for i, a := range b.Actions {
		resp.Adjustments = append(resp.Adjustments, &pb.BudgetAdjustment{Order: int32(i + 1), Action: adjustmentOf(a), AffixIndex: -1, After: a})
	}
	for i, st := range res.Steps {
		resp.Steps = append(resp.Steps, &pb.GenerationStep{Order: int32(i + 1), Step: st.Step, RngStream: st.Stream.Purpose.String(),
			RngStep: int32(st.Stream.Seq), Result: st.Result})
	}
	return resp, nil
}

func adjustmentOf(a string) pb.BudgetAdjustmentAction {
	switch a {
	case item.ActionLowerBaseShare:
		return pb.BudgetAdjustmentAction_BUDGET_ADJUSTMENT_ACTION_LOWER_BASE_SHARE
	case item.ActionDowngradeTier:
		return pb.BudgetAdjustmentAction_BUDGET_ADJUSTMENT_ACTION_LOWER_AFFIX_TIER
	case item.ActionRerollCheaper:
		return pb.BudgetAdjustmentAction_BUDGET_ADJUSTMENT_ACTION_SWITCH_AFFIX_FAMILY
	case item.ActionDropLast:
		return pb.BudgetAdjustmentAction_BUDGET_ADJUSTMENT_ACTION_DROP_AFFIX
	}
	return pb.BudgetAdjustmentAction_BUDGET_ADJUSTMENT_ACTION_UNSPECIFIED
}
