package calc

import (
	"errors"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// microPerBPS converts basis points to _micro (1000000 = 1).
const microPerBPS = microScale / num.BPSScale

// calcSoul turns CalcSoul into soul.PassiveBudget, soul.PassiveSources,
// soul.AbilityValue and soul.Fuse calls (02_requirements/08 §5–§8, §12).
func calcSoul(c *call, req *pb.CalcSoulRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	for _, p := range []bind.Package{bind.Soul, bind.Realm} {
		if err := env.Bundle.Err(p); err != nil {
			return nil, unbound(p, err)
		}
	}
	sp, rp := env.Bundle.Soul.Params, env.Bundle.Realm.Params
	grade := build.Grade(req.GetQualityId())
	apt, err := aptitudeBPS(req.GetAptitudeMicro())
	if err != nil {
		return nil, err
	}
	var g *soul.GradeRow
	for i := range sp.Grades {
		if sp.Grades[i].Grade == grade {
			g = &sp.Grades[i]
		}
	}
	species := soulSpecies(sp, build.SpeciesID(req.GetSpeciesId()))
	if g == nil || species == nil {
		return nil, invalid("unknown species or quality", "species_id", "quality_id")
	}
	budget, err := soul.PassiveBudget(sp, grade, apt)
	if err != nil {
		return nil, invalid(err.Error(), "aptitude_micro")
	}
	resp := &pb.CalcSoulResponse{QualityMultFp: int32(g.Coefficient), PassiveBudgetMicro: budget * microPerBPS}
	for _, v := range species.Values {
		val, err := soul.AbilityValue(sp, species.Species, grade, apt, v.ID)
		if err != nil {
			return nil, fromRules(err)
		}
		resp.SkillValues = append(resp.SkillValues, &pb.SoulSkillValue{Component: v.ID, BaseMicro: v.Base, ScaledMicro: val, Scales: v.Scales})
	}
	if req.GetPassiveId() != "" {
		if resp.Passive, err = soulPassive(sp, rp, req, apt); err != nil {
			return nil, err
		}
	}
	if req.GetSynthesis() != nil {
		if resp.Synthesis, err = soulSynthesis(sp, req.GetSynthesis(), c.seed); err != nil {
			return nil, err
		}
	}
	return resp, nil
}

func aptitudeBPS(micro int64) (num.BPS, error) {
	if micro <= 0 || micro%microPerBPS != 0 || micro > int64(num.BPSScale)*microPerBPS*10 {
		return 0, invalid("aptitude_micro must be a positive multiple of 100", "aptitude_micro")
	}
	return num.BPS(micro / microPerBPS), nil
}

func soulSpecies(p soul.Params, id build.SpeciesID) *soul.SpeciesRow {
	for i := range p.Species {
		if p.Species[i].Species == id {
			return &p.Species[i]
		}
	}
	return nil
}

func soulPassive(sp soul.Params, rp realm.Params, req *pb.CalcSoulRequest, apt num.BPS) (*pb.SoulPassiveValue, error) {
	anchors, err := realm.Anchors(rp, build.Node(req.GetWearerNode()))
	if err != nil {
		return nil, invalid(err.Error(), "wearer_node")
	}
	inst := build.SoulInstance{SpeciesID: build.SpeciesID(req.GetSpeciesId()), Grade: build.Grade(req.GetQualityId()), Aptitude: apt,
		PassiveAffix: build.PassiveID(req.GetPassiveId())}
	srcs, err := soul.PassiveSources(sp, inst, anchors)
	if err != nil {
		return nil, invalid(err.Error(), "passive_id")
	}
	out := &pb.SoulPassiveValue{PassiveId: req.GetPassiveId()}
	if len(srcs) > 0 {
		out.StatId, out.ResolvedValue = string(srcs[0].Stat), srcs[0].Raw
	}
	return out, nil
}

// soulSynthesis runs soul.Fuse on the request's parents with RNG_GEN seeded
// from ctx.seed; a refused fusion reports the reason instead of failing.
func soulSynthesis(sp soul.Params, in *pb.SoulSynthesisInput, seed uint64) (*pb.SoulSynthesisResult, error) {
	var parents []soul.Parent
	for _, pr := range in.GetParents() {
		apt, err := aptitudeBPS(pr.GetAptitudeMicro())
		if err != nil {
			return nil, err
		}
		parents = append(parents, soul.Parent{Category: soul.SourceCategory(pr.GetSourceType()), Instance: build.SoulInstance{
			SpeciesID: build.SpeciesID(pr.GetSpeciesId()), Grade: build.Grade(pr.GetQualityId()), Aptitude: apt, SoulRealm: build.RealmID(pr.GetSoulRealmId())}})
	}
	res, err := soul.Fuse(sp, soul.FuseInput{GenEventID: seed, Parents: parents, Source: build.SourceInfo{Type: "FUSE"}}, contract.PlatformStreams{})
	if errors.Is(err, soul.ErrBadInput) || errors.Is(err, soul.ErrUnknown) {
		return &pb.SoulSynthesisResult{RejectReason: fuseReject(sp, parents)}, nil
	}
	if err != nil {
		return nil, fromRules(err)
	}
	inst := res.Instance
	out := &pb.SoulSynthesisResult{Allowed: true, OutputQualityId: string(inst.Grade), SpiritEssenceAmount: res.Costs.Essence,
		SpiritStoneAmount: res.Costs.SpiritStone, OutputSoulRealmId: string(inst.SoulRealm), Bound: inst.Binding,
		SeededRoll: &pb.SoulRoll{AptitudeMicro: int64(inst.Aptitude) * microPerBPS, PassiveId: string(inst.PassiveAffix), MutationId: string(inst.MutationID)}}
	for _, r := range sp.Realms {
		if r.Realm == inst.SoulRealm {
			out.RealmRadicand = int32(r.Radicand)
		}
	}
	return out, nil
}

// fuseReject names why soul.Fuse refused: mixed species, an ineligible
// source category, or a grade without a fusion step.
func fuseReject(sp soul.Params, parents []soul.Parent) pb.ProductionRejectReason {
	if len(parents) == 0 {
		return pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_INPUT_NOT_ELIGIBLE
	}
	for _, p := range parents[1:] {
		if p.Instance.SpeciesID != parents[0].Instance.SpeciesID {
			return pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_SPECIES_MISMATCH
		}
	}
	for _, rule := range sp.Craft.Fuse {
		if rule.From != parents[0].Instance.Grade {
			continue
		}
		for _, p := range parents {
			if !slices.Contains(rule.ParentCategories, p.Category) {
				return pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_INPUT_NOT_ELIGIBLE
			}
		}
		return pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_INPUT_NOT_ELIGIBLE
	}
	return pb.ProductionRejectReason_PRODUCTION_REJECT_REASON_QUALITY_NOT_ALLOWED
}
