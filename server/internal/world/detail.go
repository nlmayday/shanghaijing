package world

import (
	"context"
	"sync"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Settlement details of a test range (TR-14, architecture rule D2,
// P1-A20). Every damage, DOT tick and shield settled in a range is kept as
// a SettlementDetail: its terms (each step's factor and addend, so the
// steps multiplied and added restore the final value), both panel
// versions, the formula version, the config hash and the RNG seed, and the
// random control in force. The terms are built from the formula library's
// own record (rules/combat HitTerms, ShieldTerms); nothing is computed
// twice. Open maps keep no details: only GM sessions see any detail, and
// players' frames never carry one.

// detailKeep is how many recent settlements a range keeps (engineering
// size: about a minute of a busy range; older ones are dropped).
const detailKeep = 4096

// detailRing is a range's recent settlement details. The loop appends; a
// GM query reads under the mutex.
type detailRing struct {
	params combat.Params
	mu     sync.Mutex
	ring   []*pb.SettlementDetail
	latest uint64
	// unbounded keeps every detail (an offline replay).
	unbounded bool
}

func newDetailRing(p combat.Params) *detailRing { return &detailRing{params: p} }

// put appends d, dropping the oldest half when the ring is full.
func (r *detailRing) put(d *pb.SettlementDetail) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.ring) >= detailKeep && !r.unbounded {
		r.ring = append(r.ring[:0], r.ring[len(r.ring)/2:]...)
	}
	r.ring = append(r.ring, d)
	r.latest = d.GetSettlementId()
}

// after returns the kept details after settlement ID id, oldest first.
func (r *detailRing) after(id uint64) ([]*pb.SettlementDetail, uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*pb.SettlementDetail
	for _, d := range r.ring {
		if d.GetSettlementId() > id {
			out = append(out, d)
		}
	}
	return out, r.latest
}

// all returns every kept detail, oldest first.
func (r *detailRing) all() []*pb.SettlementDetail {
	out, _ := r.after(0)
	return out
}

// shieldPublisher is the scene's ShieldLog output of a range: shields take
// a settlement ID from the same sequence as hits.
func (h *logHub) shieldPublisher() func(zone.Tick, *resolve.ShieldDetail, bool) {
	return func(t zone.Tick, d *resolve.ShieldDetail, marked bool) {
		h.seq++
		if h.details != nil {
			h.details.put(shieldDetail(h.seq, t, h.details.params, d, marked))
		}
	}
}

// critControl is the proto form of a crit control.
func critControl(c resolve.Crit) pb.RangeCritControl {
	switch c {
	case resolve.CritAlways:
		return pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_CRIT
	case resolve.CritNever:
		return pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_NO_CRIT
	}
	return pb.RangeCritControl_RANGE_CRIT_CONTROL_NONE
}

func termsOf(ts []combat.Term) []*pb.SettlementTerm {
	out := make([]*pb.SettlementTerm, 0, len(ts))
	for _, t := range ts {
		out = append(out, &pb.SettlementTerm{Step: string(t.Step), Factor: t.Factor, Add: t.Add, ValueAfter: t.Value})
	}
	return out
}

// hitDetail is one damage settlement (a direct hit or a DOT tick).
func hitDetail(id uint64, t zone.Tick, p combat.Params, d *resolve.Detail, marked bool) *pb.SettlementDetail {
	kind, in := pb.SettlementKind_SETTLEMENT_KIND_DAMAGE, d.In
	if d.Periodic {
		kind, in = pb.SettlementKind_SETTLEMENT_KIND_DOT, d.Dot.HitInput(d.Tick)
	}
	terms, _ := combat.HitTerms(p, in, d.Hit) // an error leaves the terms empty; the formula already accepted this input
	h := &d.Hit
	return &pb.SettlementDetail{SettlementId: id, Kind: kind, Tick: t.Seq, AtUnixMs: int64(t.At), RootEventId: d.EventID,
		HitSeq: d.HitSeq, SourceEntityId: uint64(d.Attacker), TargetEntityId: uint64(d.Target), SkillId: string(d.Skill),
		EffectId: d.Dot.StatusID, SourcePanelVersion: h.AttackerPanelVersion, TargetPanelVersion: h.TargetPanelVersion,
		FormulaVersion: h.FormulaVersion, ConfigHash: h.ConfigHash, RngEventId: d.RNGEvent, Terms: termsOf(terms),
		Final: h.Final, ShieldAbsorbed: d.Applied.Shielded, HpDamage: d.Applied.HPDamage, Critical: h.Critical, Blocked: h.Blocked,
		Forced: d.Forced, FixedSeed: d.Control.Seed != 0, CritControl: critControl(d.Control.Crit), TestMarked: marked}
}

// shieldDetail is one shield settlement.
func shieldDetail(id uint64, t zone.Tick, p combat.Params, d *resolve.ShieldDetail, marked bool) *pb.SettlementDetail {
	terms, _ := combat.ShieldTerms(p, d.In, d.Result)
	r := &d.Result
	return &pb.SettlementDetail{SettlementId: id, Kind: pb.SettlementKind_SETTLEMENT_KIND_SHIELD, Tick: t.Seq, AtUnixMs: int64(t.At),
		RootEventId: d.EventID, SourceEntityId: uint64(d.Source), TargetEntityId: uint64(d.Target), SkillId: string(d.Skill),
		EffectId: d.Effect, SourcePanelVersion: r.CasterPanelVersion, TargetPanelVersion: r.TargetPanelVersion,
		FormulaVersion: r.FormulaVersion, ConfigHash: r.ConfigHash, Terms: termsOf(terms), Final: r.Effective,
		CritControl: pb.RangeCritControl_RANGE_CRIT_CONTROL_NONE, TestMarked: marked}
}

// rangeOf is the caller's own test range by ID: a caller without a GM
// session is PERMISSION_DENIED, an open map GM_RANGE_ONLY, another
// session's range PERMISSION_DENIED.
func (s *Service) rangeOf(by port.GMCaller, id string) (*instance, error) {
	if by.SessionID == "" {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "test range tools need a GM session")
	}
	in, ok := s.instanceByID(port.MapInstanceID(id))
	switch {
	case !ok:
		return nil, unavailable(id)
	case in.rng == nil:
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY, "%s is not a test range", in.id)
	case in.rng.owner != by.SessionID:
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "%s belongs to another GM session", in.id)
	}
	return in, nil
}

// GetSettlementDetails returns the caller's range's kept settlement
// details after a settlement ID (TR-14).
func (s *Service) GetSettlementDetails(_ context.Context, by port.GMCaller, req *pb.GetSettlementDetailsRequest) (*pb.GetSettlementDetailsResponse, error) {
	in, err := s.rangeOf(by, req.GetMapInstanceId())
	if err != nil {
		return nil, err
	}
	in.rng.touch()
	ds, latest := in.logs.details.after(req.GetAfterSettlementId())
	return &pb.GetSettlementDetailsResponse{Details: ds, LatestSettlementId: latest}, nil
}
