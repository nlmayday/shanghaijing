package calc

import (
	"errors"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// Source IDs and group of the standard equipment share (02_requirements/06 §4).
const (
	stdEquipGroup = attr.Group("equip.standard")
	stdEquipID    = "equip.standard."
)

var kindOf = map[pb.AttributeValueKind]attr.ValueKind{
	pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_FLAT:             attr.KindFixed,
	pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_PERCENT:          attr.KindRatio,
	pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_INDEPENDENT_MULT: attr.KindIndependentMultiplier,
}

var layerOf = map[pb.AttributeLayer]attr.Layer{
	pb.AttributeLayer_ATTRIBUTE_LAYER_PERMANENT: attr.LayerPermanent,
	pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT:    attr.LayerCombat,
}

// calcAttributePanel aggregates bare sources (realm.NakedSources), the
// standard equipment share (realm.StandardEquipmentShare) and the request's
// extra sources with attr.Aggregate, once per layer.
func calcAttributePanel(c *call, req *pb.CalcAttributePanelRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	for _, p := range []bind.Package{bind.Realm, bind.Attr} {
		if err := env.Bundle.Err(p); err != nil {
			return nil, unbound(p, err)
		}
	}
	rp, ap := env.Bundle.Realm.Params, env.Bundle.Attr.Params
	node := build.Node(req.GetNode())
	anchors, err := realm.Anchors(rp, node)
	if err != nil {
		return nil, invalid(err.Error(), "node")
	}
	bare, err := realm.NakedSources(rp, node, build.ClassID(req.GetClassId()))
	if err != nil {
		return nil, invalid(err.Error(), "class_id")
	}
	resp := &pb.CalcAttributePanelResponse{CapVersion: ap.CapVersion}
	sources := append([]attr.Source(nil), bare...)
	for _, s := range bare {
		resp.BareStats = append(resp.BareStats, &pb.StatValue{StatId: string(s.Stat), Value: s.Raw})
	}
	if req.GetIncludeStandardEquipment() {
		eq, err := realm.StandardEquipmentShare(rp, node)
		if err != nil {
			return nil, fromRules(err)
		}
		for _, v := range []struct {
			stat attr.StatID
			raw  int64
		}{{attr.StatAtkAverage, eq.Attack}, {attr.StatHPMax, eq.HP}, {attr.StatDef, eq.Defense}} {
			resp.EquipmentStats = append(resp.EquipmentStats, &pb.StatValue{StatId: string(v.stat), Value: v.raw})
			sources = append(sources, attr.Source{ID: attr.SourceID(stdEquipID + string(v.stat)), Group: stdEquipGroup, Stat: v.stat,
				Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: v.raw})
		}
	}
	extra, err := extraSources(req.GetExtraSources())
	if err != nil {
		return nil, err
	}
	sources = append(sources, extra...)
	ctx := attr.Context{Anchors: anchors}
	perm, err := attr.Aggregate(ap, attr.LayerPermanent, sources, ctx)
	if err != nil {
		return nil, fromAttr(err)
	}
	comb, err := attr.Aggregate(ap, attr.LayerCombat, sources, ctx)
	if err != nil {
		return nil, fromAttr(err)
	}
	resp.Stats = statLines(ap, sources, perm.Panel, comb.Panel)
	if req.GetTargetCritResistBps() > 0 {
		if err := versusTarget(env, resp.Stats, comb.Snapshot, int64(req.GetTargetCritResistBps())); err != nil {
			return nil, err
		}
	}
	return resp, nil
}

// versusTarget fills the crit chance against a target with the request's crit
// resist: combat.CritTerms (02_requirements/05 §4.2) on the combat snapshot.
func versusTarget(env *Env, lines []*pb.StatLine, snap attr.Snapshot, resistBps int64) error {
	if err := env.Bundle.Err(bind.Combat); err != nil {
		return unbound(bind.Combat, err)
	}
	var target attr.Snapshot
	i, _ := attr.StatCritResist.Index()
	target.Values[i] = resistBps
	chance := int64(combat.CritTerms(env.Bundle.Combat.Params, snap, target).Chance)
	for _, l := range lines {
		if l.GetStatId() == string(attr.StatCritChance) {
			l.VersusTargetValue = proto.Int64(chance)
		}
	}
	return nil
}

func extraSources(in []*pb.AttributeSourceInput) ([]attr.Source, error) {
	var out []attr.Source
	for _, s := range in {
		kind, ok1 := kindOf[s.GetKind()]
		layer, ok2 := layerOf[s.GetLayer()]
		if !ok1 || !ok2 || s.GetSourceId() == "" {
			return nil, invalid("extra source needs source_id, kind and layer", "extra_sources")
		}
		src := attr.Source{ID: attr.SourceID(s.GetSourceId()), Group: attr.Group(s.GetGroup()), Stat: attr.StatID(s.GetStatId()),
			Kind: kind, Layer: layer, Raw: s.GetRawValue()}
		for _, t := range s.GetConditionTags() {
			src.Conditions = append(src.Conditions, attr.ConditionTag(t))
		}
		out = append(out, src)
	}
	return out, nil
}

// fromAttr maps attr's source errors to INVALID_ARGUMENT.
func fromAttr(err error) error {
	for _, target := range []error{attr.ErrInvalidSource, attr.ErrUnauthorisedMultiplier, attr.ErrNoPermanentSource} {
		if errors.Is(err, target) {
			return invalid(err.Error(), "extra_sources")
		}
	}
	return fromRules(err)
}

func statLines(ap attr.Params, sources []attr.Source, perm, comb attr.Panel) []*pb.StatLine {
	byID := map[attr.SourceID]attr.Source{}
	for _, s := range sources {
		byID[s.ID] = s
	}
	var out []*pb.StatLine
	for _, st := range attr.AllStats() {
		pv, cv := perm.Stats[st], comb.Stats[st]
		l := &pb.StatLine{StatId: string(st),
			RawPermanent: pv.Effective + pv.Overflow, PermanentCap: pv.Cap, PermanentValue: pv.Effective,
			RawCombat: cv.Effective + cv.Overflow, CombatCap: cv.Cap, CombatValue: cv.Effective, Overflow: cv.Overflow}
		for _, d := range cv.Sources {
			src := byID[d.SourceID]
			det := &pb.AttributeSourceDetail{SourceId: string(d.SourceID), Group: string(d.Group), Layer: layerPB(src.Layer), Kind: kindPB(src.Kind),
				RawValue: d.Raw, EffectiveValue: d.Effective, Overflow: d.Overflow, IsOverflowRow: d.Overflow > 0, CapVersion: d.CapVersion}
			for _, t := range d.Conditions {
				det.ConditionTags = append(det.ConditionTags, string(t))
			}
			l.Sources = append(l.Sources, det)
		}
		out = append(out, l)
	}
	return out
}

func layerPB(l attr.Layer) pb.AttributeLayer {
	for k, v := range layerOf {
		if v == l {
			return k
		}
	}
	return pb.AttributeLayer_ATTRIBUTE_LAYER_UNSPECIFIED
}

func kindPB(k attr.ValueKind) pb.AttributeValueKind {
	for p, v := range kindOf {
		if v == k {
			return p
		}
	}
	return pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_UNSPECIFIED
}
