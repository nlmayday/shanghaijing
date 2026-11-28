package calc

import (
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// capProbeBalance is a balance large enough that pk.Confiscation returns its
// cap (the cap is at most a few thousand r; 02_requirements/12 §5).
const capProbeBalance = int64(1) << 40

// sinScene is the scene a sin event is evaluated in: the open field, where
// illegal attacks and kills produce sin (02_requirements/12 §4).
const sinScene = pk.Scene("FIELD")

// calcRisk turns CalcRisk into pk.TierOf, pk.Confiscation, pk.Attack and
// pk.Kill calls (02_requirements/12 §4–§5).
func calcRisk(c *call, req *pb.CalcRiskRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	for _, p := range []bind.Package{bind.PK, bind.Realm} {
		if err := env.Bundle.Err(p); err != nil {
			return nil, unbound(p, err)
		}
	}
	pp, rp := env.Bundle.PK.Params, env.Bundle.Realm.Params
	if req.GetSinValue() < 0 || req.GetSpiritStoneBalance() < 0 {
		return nil, invalid("sin_value and spirit_stone_balance must be non-negative", "sin_value", "spirit_stone_balance")
	}
	rid, err := realm.RealmOf(rp, build.Node(req.GetNode()))
	if err != nil {
		return nil, invalid(err.Error(), "node")
	}
	sin := int64(req.GetSinValue())
	tier := pk.TierOf(pp, sin)
	resp := &pb.CalcRiskResponse{RedNameTierId: tier.Status, ConfiscationBps: int32(tier.Penalty), SoulDropChanceBps: int32(tier.SoulDrop)}
	for _, r := range pp.Realms {
		if r.Realm == rid {
			resp.RealmRadicand = int32(r.Radicand)
		}
	}
	if resp.ConfiscationCapAmount, err = pk.Confiscation(pp, sin, capProbeBalance, rid); err != nil {
		return nil, fromRules(err)
	}
	if resp.ConfiscationAmount, err = pk.Confiscation(pp, sin, req.GetSpiritStoneBalance(), rid); err != nil {
		return nil, fromRules(err)
	}
	if ev := req.GetSinEvent(); ev != nil {
		if resp.SinGain, err = sinGain(pp, sin, ev, rid); err != nil {
			return nil, err
		}
	}
	if resp.Grottos, err = grottoCollateral(env, pp); err != nil {
		return nil, err
	}
	return resp, nil
}

// grottoCollateral quotes one collateral share per cave of pk.Caves
// (pk.QuoteCollateral with econ.Valuer, 12 §8, 11 §7.6); the expected loss
// per death is the cave's drop rate × the share. No caves, no rows.
func grottoCollateral(env *Env, pp pk.Params) ([]*pb.GrottoCollateral, error) {
	if len(pp.Caves) == 0 {
		return nil, nil
	}
	if err := env.Bundle.Err(bind.Econ); err != nil {
		return nil, unbound(bind.Econ, err)
	}
	v := econ.NewValuer(env.Bundle.Econ.Params)
	out := make([]*pb.GrottoCollateral, 0, len(pp.Caves))
	for _, c := range pp.Caves {
		q, err := pk.QuoteCollateral(pp, c.Cave, v)
		if err != nil {
			return nil, fromRules(err)
		}
		loss, err := num.MulDiv(q.Amount*microScale, int64(c.Drop), num.BPSScale, num.Floor)
		if err != nil {
			return nil, internalErr(err.Error())
		}
		out = append(out, &pb.GrottoCollateral{GrottoId: string(c.Cave), RegionRealmId: string(c.Realm), MinSoulQualityId: string(c.MinGrade),
			CollateralAmount: q.Amount, SoulDropRateBps: int32(c.Drop), ExpectedLossMicro: loss})
	}
	return out, nil
}

func sinGain(pp pk.Params, sin int64, ev *pb.SinEventInput, rid build.RealmID) (*pb.SinGain, error) {
	scenePresent := false
	for _, s := range pp.Scenes {
		scenePresent = scenePresent || s.Scene == sinScene
	}
	if !scenePresent {
		return nil, notImplemented("等数据录入：pk/scene_rules 仍为草稿，取不到野外场景的罪恶规则")
	}
	if ev.GetRealmGap() < 0 {
		return nil, invalid("realm_gap must be non-negative", "sin_event.realm_gap")
	}
	order := 0
	for _, r := range pp.Realms {
		if r.Realm == rid {
			order = r.Order
		}
	}
	st := pk.SinState{Value: sin}
	out := &pb.SinGain{}
	if ev.GetIllegalAttack() {
		cs, next, err := pk.Attack(pp, st, pk.AttackEvent{Victim: "victim", Scene: sinScene})
		if err != nil {
			return nil, fromRules(err)
		}
		st = next
		for _, c := range cs {
			out.AttackSin += int32(c.Delta)
		}
	}
	if ev.GetIllegalKill() {
		cs, next, err := pk.Kill(pp, st, pk.KillEvent{Victim: "victim", Scene: sinScene, Mutual: ev.GetMutualFight(),
			AttackerRealmOrder: order + int(ev.GetRealmGap()), VictimRealmOrder: order})
		if err != nil {
			return nil, fromRules(err)
		}
		st = next
		for _, c := range cs {
			if c.Reason == pk.ReasonKill {
				out.KillSin += int32(c.Delta)
			} else {
				out.AttackSin += int32(c.Delta)
			}
		}
	}
	// realm_gap_bonus_bps stays unset: pk.Kill folds it into the kill sin and
	// does not return it separately.
	out.KillSinBase = int32(pp.KillPoints)
	out.Total = int32(st.Value - sin)
	return out, nil
}
