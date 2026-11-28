package calc

import (
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// maxApplications bounds apply_offsets_ms in one request.
const maxApplications = 64

func calcControl(c *call, req *pb.CalcControlDurationRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if err := env.Bundle.Err(bind.Combat); err != nil {
		return nil, unbound(bind.Combat, err)
	}
	p := env.Bundle.Combat.Params
	status, ok := statusOfGroup(p, req.GetDrGroup())
	if !ok {
		return nil, invalid("unknown dr_group "+req.GetDrGroup(), "dr_group")
	}
	offsets := req.GetApplyOffsetsMs()
	switch {
	case req.GetBaseDurationMs() < 0 || req.GetBaseDurationMs() > maxInput:
		return nil, invalid("base_duration_ms out of range", "base_duration_ms")
	case len(offsets) == 0 || len(offsets) > maxApplications:
		return nil, invalid("give 1–64 apply offsets", "apply_offsets_ms")
	}
	for i, o := range offsets {
		if o < 0 || o > maxInput || (i > 0 && o < offsets[i-1]) {
			return nil, invalid("apply offsets must be non-negative and ascending", "apply_offsets_ms")
		}
	}
	tenacity, err := effectiveTenacity(env, int64(req.GetTenacityBps()))
	if err != nil {
		return nil, err
	}
	resp := &pb.CalcControlDurationResponse{EffectiveTenacityBps: int32(tenacity)}
	st := combat.ControlState{}
	for i, o := range offsets {
		before := drCount(st, status.DRGroup)
		r, next, err := combat.ApplyControl(p, combat.ControlInput{StatusID: status.ID, Base: num.Millis(req.GetBaseDurationMs()), Tenacity: num.BPS(tenacity), At: num.Millis(o), SuperArmor: req.GetSuperArmor()}, st)
		if err != nil {
			return nil, fromRules(err, "dr_group")
		}
		st = next
		app := &pb.ControlApplication{Index: int32(i), OffsetMs: o, DrStep: int32(r.Step), DurationMs: int64(r.Duration), Immune: r.Immune || !r.Applied, DrResetBefore: before > 0 && r.Step == 0}
		if r.Step < len(p.Control.DRSteps) {
			app.DrFactorBps = int32(p.Control.DRSteps[r.Step])
		}
		resp.Applications = append(resp.Applications, app)
	}
	return resp, nil
}

// statusOfGroup picks the first status of the DR group from the status
// dictionary; every status of a group shares its DR sequence (§7.1).
func statusOfGroup(p combat.Params, group string) (combat.StatusDef, bool) {
	if group == "" {
		return combat.StatusDef{}, false
	}
	for _, s := range p.Control.Statuses {
		if s.DRGroup == group && s.Stack == combat.StackDRGroup {
			return s, true
		}
	}
	return combat.StatusDef{}, false
}

func drCount(st combat.ControlState, group string) int {
	for _, g := range st.Groups {
		if g.Group == group {
			return g.Count
		}
	}
	return 0
}

// effectiveTenacity caps TENACITY through the attr package when it is bound
// (combat layer, 02_requirements/05 §10.2); without it the value passes
// through and ApplyControl clamps it to [0, 100%].
func effectiveTenacity(env *Env, raw int64) (int64, error) {
	if raw < 0 || raw > maxInput {
		return 0, invalid("tenacity_bps out of range", "tenacity_bps")
	}
	if !env.Bundle.Attr.OK() {
		return min(raw, num.BPSScale), nil
	}
	// The cap table also holds anchor-relative caps, which need some node's
	// anchors; tenacity's cap is absolute, so the first node serves.
	var ctx attr.Context
	if env.Bundle.Realm.OK() && len(env.Bundle.Realm.Params.Nodes) > 0 {
		a, err := realm.Anchors(env.Bundle.Realm.Params, env.Bundle.Realm.Params.Nodes[0].Node)
		if err != nil {
			return 0, fromRules(err)
		}
		ctx.Anchors = a
	}
	agg, err := attr.Aggregate(env.Bundle.Attr.Params, attr.LayerCombat, []attr.Source{{ID: "workbench", Group: "workbench", Stat: attr.StatTenacity, Kind: attr.KindFixed, Layer: attr.LayerCombat, Raw: raw}}, ctx)
	if err != nil {
		return 0, fromRules(err, "tenacity_bps")
	}
	v, _ := agg.Snapshot.Get(attr.StatTenacity)
	return v, nil
}
