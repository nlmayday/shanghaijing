package world

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Attribute sources of an entity (TR-15, 02_requirements/05 §10.5,
// P1-A20): each stat's effective value, cap and overflow with one row per
// source (source_id, group, raw, effective, overflow, cap_version) and a
// grey overflow row where a cap cut. The panel is aggregated on the
// entity's loop from the same providers as its settled panel, on demand.

// GetAttributeSources answers a GM session's attribute page for a target
// on an open map or in its own range.
func (s *Service) GetAttributeSources(ctx context.Context, by port.GMCaller, req *pb.GetAttributeSourcesRequest) (*pb.GetAttributeSourcesResponse, error) {
	if by.SessionID == "" {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "attribute sources need a GM session")
	}
	layer := attr.LayerPermanent
	if req.GetLayer() == pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT {
		layer = attr.LayerCombat
	}
	return gmOnTarget(ctx, s, by, req.GetTarget(), func(_ zone.Tick, in *instance, e *entity.Entity) (*pb.GetAttributeSourcesResponse, pb.ErrorCode) {
		panel, src, err := in.sc.AttributePanel(e, layer)
		if err != nil {
			return nil, pb.ErrorCode_ERROR_CODE_INTERNAL
		}
		return sourcesReply(panel, src, req.GetLayer()), 0
	})
}

// sourceKey finds a detail row's source (kind and layer are not on the
// row).
type sourceKey struct {
	id   attr.SourceID
	stat attr.StatID
	raw  int64
}

func sourcesReply(p attr.Panel, src []attr.Source, layer pb.AttributeLayer) *pb.GetAttributeSourcesResponse {
	if layer == pb.AttributeLayer_ATTRIBUTE_LAYER_UNSPECIFIED {
		layer = pb.AttributeLayer_ATTRIBUTE_LAYER_PERMANENT
	}
	bySrc := make(map[sourceKey]attr.Source, len(src))
	for _, s := range src {
		bySrc[sourceKey{s.ID, s.Stat, s.Raw}] = s
	}
	out := &pb.GetAttributeSourcesResponse{PanelVersion: p.Version, Layer: layer, FormulaVersion: p.FormulaVersion, CapVersion: p.CapVersion}
	for _, id := range attr.AllStats() {
		out.Stats = append(out.Stats, statLineOf(p.Stats[id], p.Layer, bySrc))
	}
	return out
}

// statLineOf is one stat with its rows; raw is the uncapped total
// (effective value plus overflow), set on the panel's layer.
func statLineOf(v attr.StatValue, layer attr.Layer, bySrc map[sourceKey]attr.Source) *pb.StatLine {
	l := &pb.StatLine{StatId: string(v.Stat), Overflow: v.Overflow}
	raw := v.Effective + v.Overflow
	if layer == attr.LayerCombat {
		l.RawCombat, l.CombatValue, l.CombatCap = raw, v.Effective, v.Cap
	} else {
		l.RawPermanent, l.PermanentValue, l.PermanentCap = raw, v.Effective, v.Cap
	}
	for _, d := range v.Sources {
		row := &pb.AttributeSourceDetail{SourceId: string(d.SourceID), Group: string(d.Group), RawValue: d.Raw,
			EffectiveValue: d.Effective, Overflow: d.Overflow, CapVersion: d.CapVersion, ConditionTags: tags(d.Conditions)}
		if !d.Active {
			row.EffectiveValue, row.Overflow = 0, 0
		}
		row.Layer, row.Kind = sourceKind(bySrc, d, v.Stat)
		l.Sources = append(l.Sources, row)
	}
	if v.Overflow > 0 {
		l.Sources = append(l.Sources, &pb.AttributeSourceDetail{SourceId: "overflow", Overflow: v.Overflow, IsOverflowRow: true})
	}
	return l
}

// sourceKind is a row's layer and kind from its source (an attack row is
// the average's source).
func sourceKind(bySrc map[sourceKey]attr.Source, d attr.SourceDetail, stat attr.StatID) (pb.AttributeLayer, pb.AttributeValueKind) {
	s, ok := bySrc[sourceKey{d.SourceID, stat, d.Raw}]
	if !ok {
		s, ok = bySrc[sourceKey{d.SourceID, attr.StatAtkAverage, d.Raw}]
	}
	if !ok {
		return pb.AttributeLayer_ATTRIBUTE_LAYER_UNSPECIFIED, pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_UNSPECIFIED
	}
	layer := pb.AttributeLayer_ATTRIBUTE_LAYER_PERMANENT
	if s.Layer == attr.LayerCombat {
		layer = pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT
	}
	kind := pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_FLAT
	switch s.Kind {
	case attr.KindRatio:
		kind = pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_PERCENT
	case attr.KindIndependentMultiplier:
		kind = pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_INDEPENDENT_MULT
	}
	return layer, kind
}

func tags(cs []attr.ConditionTag) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, string(c))
	}
	return out
}
