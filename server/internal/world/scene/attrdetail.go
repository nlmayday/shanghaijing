package scene

import (
	"cmp"
	"slices"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The character window's attribute breakdown (P2-S07c follow-up,
// UI-CHAR-002, 02_requirements/05 §10.5). Lifecycle:
//
//   - AttributeDetailRequest{subscribe: true} subscribes (repeating it is
//     harmless) and is answered with the full view and its request_id: at
//     once from the settled panel, or, when the panel is stale, by this
//     tick's recomputation (same version as its AttributesSync).
//   - While subscribed every whole recomputation (refresh, gear, GM) pushes
//     the full view with an empty request_id, to the player only, with the
//     recomputation's panel version; the view is split by the same
//     aggregation (attrs.RefreshDetail). Unsubscribed, nothing extra is
//     aggregated or allocated.
//   - {subscribe: false} ends it and is not answered (proto).
//   - Leaving the world (disconnect) drops the entity and the subscription;
//     entering again starts unsubscribed and the client subscribes again.
//   - A map change carries the subscription in the loadout
//     (Loadout.AttrDetail): the new map pushes the view at the first tick
//     after the join snapshot (proto: 换图后服务端自动恢复订阅).
//
// The request is handled before any other state check (proto: 先于其他状态处理);
// no new error codes: a failed aggregation answers INTERNAL.

// rowGroup groups for the client: provider kinds onto AttributeSourceGroup.
var rowGroup = map[attr.ProviderKind]pb.AttributeSourceGroup{
	attr.ProviderRealm:       pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_BASE,
	attr.ProviderEquipment:   pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_EQUIPMENT,
	attr.ProviderEnhancement: pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_EQUIPMENT,
	attr.ProviderSetBonus:    pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_SET,
	attr.ProviderSoul:        pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_BEAST_SOUL,
	attr.ProviderEffect:      pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_TEMPORARY,
}

// Source IDs of the rows that are not a provider's: the stat floor and the
// attack interval shaped from its average (attr.StatValue.Adjustment), and
// the cut of the realm caps (attr.StatValue.Overflow; ISS-323 ruling C:
// one row "超出本境界上限 −N", raw 0, the overflow on it, absent without a
// cut). Source rows carry no overflow.
const (
	adjustFloorID  = "rule:stat_floor"
	adjustAttackID = "rule:attack_spread"
	capCutID       = "rule:stat_cap"
)

// attrDetailCommand handles AttributeDetailRequest; it reports whether cmd
// was one.
func (s *Scene) attrDetailCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetAttributeDetailRequest()
	if in == nil {
		return false
	}
	if !in.GetSubscribe() {
		e.Skills.AttrDetail, e.DetailDue, e.DetailReq = false, false, ""
		return true
	}
	e.Skills.AttrDetail = true
	req := cmd.Envelope.GetRequestId()
	if s.attrs != nil && e.Attrs.Dirty() {
		e.DetailDue, e.DetailReq = true, req // answered by this tick's recomputation
		return true
	}
	s.sendDetail(t, e, req)
	return true
}

// unansweredQuery reports a command notInMap leaves unanswered: an
// unsubscribe is never answered.
func unansweredQuery(env *pb.Envelope) bool {
	in := env.GetAttributeDetailRequest()
	return in != nil && !in.GetSubscribe()
}

// sendDetail aggregates e's settled panel with the attribution and sends
// the view with requestID.
func (s *Scene) sendDetail(t zone.Tick, e *entity.Entity, requestID string) {
	var d attrs.Detail
	if s.attrs != nil {
		var err error
		if d, err = s.attrs.Detail(e); err != nil {
			s.attrErrs++
			e.DetailDue, e.DetailReq = false, ""
			if requestID != "" {
				s.replyID(t, e, requestID, pb.ErrorCode_ERROR_CODE_INTERNAL)
			}
			return
		}
	}
	s.sendView(t, e, requestID, d)
}

// sendView sends player e the view built from d and settles what was owed.
func (s *Scene) sendView(t zone.Tick, e *entity.Entity, requestID string, d attrs.Detail) {
	e.DetailDue, e.DetailReq = false, ""
	if s.cfg.Downlink == nil || e.Conn == "" {
		return
	}
	s.sendLogged(e.Character, e.Conn, requestID, "attribute detail not sent", &pb.Envelope{RequestId: requestID,
		ServerTick: t.Seq, Payload: &pb.Envelope_AttributeDetailView{AttributeDetailView: detailView(e, d)}})
}

// detailView is the full view: every stat in §2.1 order with e's value,
// both caps, and the rows of d grouped by (group, source_id) in that order.
func detailView(e *entity.Entity, d attrs.Detail) *pb.AttributeDetailView {
	ids := attr.AllStats()
	out := &pb.AttributeDetailView{PanelVersion: e.Stats.PanelVersion, Attributes: make([]*pb.AttributeDetail, 0, len(ids))}
	for i, id := range ids {
		v := d.Panel.Stats[id]
		a := &pb.AttributeDetail{StatId: string(id), Value: e.Stats.Values[i]}
		if v.HasPermanentCap {
			a.PermanentCap = &v.PermanentCap
		}
		if v.HasCombatCap {
			a.CombatCap = &v.CombatCap
		}
		a.Sources = detailRows(id, v, d)
		for _, r := range a.Sources {
			a.Overflow += r.GetOverflow()
		}
		out.Attributes = append(out.Attributes, a)
	}
	return out
}

// detailRows sums one stat's attributed sources per (group, source_id) and
// adds the cap row and the adjustment row.
func detailRows(id attr.StatID, v attr.StatValue, d attrs.Detail) []*pb.AttributeSource {
	var rows []*pb.AttributeSource
	add := func(g pb.AttributeSourceGroup, sid string, raw, eff int64) {
		i := slices.IndexFunc(rows, func(r *pb.AttributeSource) bool { return r.GetGroup() == g && r.GetSourceId() == sid })
		if i < 0 {
			rows = append(rows, &pb.AttributeSource{Group: g, SourceId: sid, CapVersion: d.Panel.CapVersion})
			i = len(rows) - 1
		}
		rows[i].RawValue += raw
		rows[i].EffectiveValue += eff
		rows[i].Overflow = rows[i].RawValue - rows[i].EffectiveValue
	}
	for _, sd := range v.Sources {
		if !sd.Active || (sd.Contribution == 0 && sd.Share == 0) {
			continue
		}
		g, sid := sourceGroup(d.Owners[sd.SourceID], sd.SourceID)
		add(g, sid, sd.Contribution, sd.Share)
	}
	if v.Overflow > 0 {
		add(pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_OTHER, capCutID, 0, -v.Overflow)
	}
	if v.Adjustment != 0 {
		sid := adjustFloorID
		if id == attr.StatAtkMin || id == attr.StatAtkMax {
			sid = adjustAttackID
		}
		add(pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_OTHER, sid, v.Adjustment, v.Adjustment)
	}
	slices.SortFunc(rows, func(a, b *pb.AttributeSource) int {
		return cmp.Or(cmp.Compare(a.GetGroup(), b.GetGroup()), cmp.Compare(a.GetSourceId(), b.GetSourceId()))
	})
	return rows
}

// sourceGroup is a source's row: the realm body under its node, a worn
// piece under its instance ID, the GM override as OTHER, effects and other
// providers under the source's own ID.
func sourceGroup(p attr.SourceProvider, id attr.SourceID) (pb.AttributeSourceGroup, string) {
	switch x := p.(type) {
	case nil:
		return pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_OTHER, string(id)
	case attrs.Equipment:
		return pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_EQUIPMENT, x.Piece.InstanceID
	case attrs.Realm:
		return pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_BASE, "node:" + strconv.Itoa(int(x.Node))
	case attrs.GM:
		return pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_OTHER, "gm"
	}
	if g, ok := rowGroup[p.ProviderKey().Kind]; ok {
		return g, string(id)
	}
	return pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_OTHER, string(id)
}
