package calc

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func statLine(resp *pb.CalcAttributePanelResponse, id string) *pb.StatLine {
	for _, l := range resp.GetStats() {
		if l.GetStatId() == id {
			return l
		}
	}
	return nil
}

func statValue(vs []*pb.StatValue, id string) int64 {
	for _, v := range vs {
		if v.GetStatId() == id {
			return v.GetValue()
		}
	}
	return -1
}

// 02_requirements/06 §4.2: node 5 青冥剑宗 bare 66 / 1440 / 30; with the
// standard equipment 126 / 2400 / 60.
func TestCalcAttributePanelNode5(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcAttributePanelResponse
	mustOK(t)(doCall(t, s, "CalcAttributePanel", &pb.CalcAttributePanelRequest{Node: 5, ClassId: "qmj", IncludeStandardEquipment: true}, &resp))
	if statValue(resp.GetBareStats(), "ATK_AVG") != 66 || statValue(resp.GetBareStats(), "HP_MAX") != 1440 || statValue(resp.GetBareStats(), "DEF") != 30 {
		t.Fatalf("bare %v", resp.GetBareStats())
	}
	if statValue(resp.GetEquipmentStats(), "ATK_AVG") != 60 || statValue(resp.GetEquipmentStats(), "HP_MAX") != 960 {
		t.Fatalf("equipment %v", resp.GetEquipmentStats())
	}
	hp := statLine(&resp, "HP_MAX")
	if hp == nil || hp.GetPermanentValue() != 2400 || hp.GetCombatValue() != 2400 || len(hp.GetSources()) != 2 {
		t.Fatalf("HP_MAX line %+v", hp)
	}
	if atk := statLine(&resp, "ATK_MIN"); atk == nil || atk.GetPermanentValue() == 0 {
		t.Fatalf("ATK_MIN line %+v", atk)
	}
	if resp.GetCapVersion() == "" || resp.GetMeta().GetConfigHash() == "" {
		t.Fatalf("identity %q %+v", resp.GetCapVersion(), resp.GetMeta())
	}
}

// An extra combat source above the crit chance combat cap is cut at the cap
// with an overflow row (02_requirements/05 §10).
func TestCalcAttributePanelOverflow(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcAttributePanelResponse
	req := &pb.CalcAttributePanelRequest{Node: 20, ClassId: "zyw", ExtraSources: []*pb.AttributeSourceInput{{
		SourceId: "buff.test", Group: "buff", StatId: "CRIT_CHANCE", Kind: pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_FLAT,
		Layer: pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT, RawValue: 9000}}}
	mustOK(t)(doCall(t, s, "CalcAttributePanel", req, &resp))
	l := statLine(&resp, "CRIT_CHANCE")
	if l == nil || l.GetCombatValue() != l.GetCombatCap() || l.GetOverflow() <= 0 {
		t.Fatalf("CRIT_CHANCE %+v", l)
	}
}

func TestCalcAttributePanelRejects(t *testing.T) {
	s := formalServer(t)
	for _, req := range []*pb.CalcAttributePanelRequest{
		{Node: 0, ClassId: "qmj"},
		{Node: 5, ClassId: "nope"},
		{Node: 5, ClassId: "qmj", ExtraSources: []*pb.AttributeSourceInput{{SourceId: "x", StatId: "NOPE", Kind: pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_FLAT, Layer: pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT}}},
	} {
		if code, _ := doCall(t, s, "CalcAttributePanel", req, &pb.CalcAttributePanelResponse{}); code != 400 {
			t.Errorf("%+v: status %d, want 400", req, code)
		}
	}
}

// Playtest step 4: permanent crit 58% and combat crit 25% on node 5 青冥, the
// target resists 20%: combat value cut at 7500, minus the resist = 5500
// (02_requirements/05 §4.2, §10).
func TestCalcAttributePanelVersusTarget(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcAttributePanelResponse
	src := func(id string, layer pb.AttributeLayer, raw int64) *pb.AttributeSourceInput {
		return &pb.AttributeSourceInput{SourceId: id, Group: id, StatId: "CRIT_CHANCE", Kind: pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_FLAT, Layer: layer, RawValue: raw}
	}
	req := &pb.CalcAttributePanelRequest{Node: 5, ClassId: "qmj", TargetCritResistBps: 2000, ExtraSources: []*pb.AttributeSourceInput{
		src("p", pb.AttributeLayer_ATTRIBUTE_LAYER_PERMANENT, 5800), src("c", pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT, 2500)}}
	mustOK(t)(doCall(t, s, "CalcAttributePanel", req, &resp))
	l := statLine(&resp, "CRIT_CHANCE")
	if l == nil || l.VersusTargetValue == nil || l.GetVersusTargetValue() != 5500 {
		t.Fatalf("CRIT_CHANCE versus target: %+v", l)
	}
	if hp := statLine(&resp, "HP_MAX"); hp.VersusTargetValue != nil {
		t.Fatalf("HP_MAX has versus target %d", hp.GetVersusTargetValue())
	}
}
