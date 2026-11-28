package calc

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// listReviewItems lists the four P0-G08 review items: the wild fan soul
// repair cap (shj-sim repair-cap), the soul fragment supply (shj-sim loot)
// and the G2 four-piece and G3 six-piece cycles (shj-sim graduation, base
// scenario at the default size).
func listReviewItems(c *call, _ *pb.ListReviewItemsRequest) (proto.Message, error) {
	env, err := c.ready()
	if err != nil {
		return nil, err
	}
	if env.Snapshot == nil {
		return nil, notImplemented("待核项需要已加载的配置快照")
	}
	at := env.LoadedAt.UnixMilli()
	resp := &pb.ListReviewItemsResponse{}
	rc, err := repairCapItem(env)
	if err != nil {
		return nil, err
	}
	rc.GeneratedAtUnixMs = at
	resp.Items = append(resp.Items, rc)
	if env.Bundle.Err(bind.Loot) == nil && env.Bundle.Err(bind.Soul) == nil && env.Bundle.Err(bind.Econ) == nil {
		fi, err := fragmentItem(env)
		if err != nil {
			return nil, err
		}
		fi.GeneratedAtUnixMs = at
		resp.Items = append(resp.Items, fi)
	}
	in, err := graduationInput(env, c.seed, 0)
	if err != nil {
		return resp, nil // graduation packages unbound: the other items stand
	}
	conc, err := sim.GraduationReviews(in)
	if err != nil {
		return nil, fromRules(err)
	}
	for _, rc := range conc {
		it := reviewItem(rc)
		it.GeneratedAtUnixMs = at
		resp.Items = append(resp.Items, it)
	}
	return resp, nil
}

func reviewItem(rc sim.ReviewConclusion) *pb.ReviewItem {
	it := &pb.ReviewItem{ItemId: rc.ID, ReportId: rc.ReportID, Scope: rc.Scope, MeetsTarget: rc.Meets, Recommendation: rc.Recommendation}
	for _, v := range rc.Inputs {
		it.Inputs = append(it.Inputs, &pb.ReviewValue{Key: v.Key, Unit: v.Unit, ValueMicro: microOf(v.Value)})
	}
	for _, v := range rc.Results {
		it.Results = append(it.Results, &pb.ReviewValue{Key: v.Key, Unit: v.Unit, ValueMicro: microOf(v.Value)})
	}
	return it
}

func repairCapItem(env *Env) (*pb.ReviewItem, error) {
	in, err := sim.NewRepairCapInput(env.Bundle, env.Snapshot)
	if err != nil {
		return nil, unbound(bind.Soul, err)
	}
	rows, err := sim.RepairCapRows(in, 1)
	if err != nil {
		return nil, fromRules(err)
	}
	it := &pb.ReviewItem{ItemId: "repair-cap", ReportId: "shj-sim repair-cap",
		Scope:       "一次维修单位成本 ÷（上限比例 × 洞天野生魂掉落率 × ceil(系统最低估值 × r_soul)），大于 1 为按价目超上限（24§5）；实收按 DEC-2026-088 每档封顶（碎片按估值先占上限，再收灵石，超出免收），判定实收不超上限。",
		MeetsTarget: true}
	it.Inputs = append(it.Inputs, &pb.ReviewValue{Key: "fragment_value", Unit: "spirit_stone", ValueMicro: in.FragmentValue * microScale})
	for _, cv := range in.Caves {
		it.Inputs = append(it.Inputs, &pb.ReviewValue{Key: "drop_rate." + cv.Tier, Unit: "ratio", ValueMicro: int64(cv.DropRate) * microPerBPS})
	}
	worst, capped := int64(0), 0
	for _, r := range rows {
		key := fmt.Sprintf("%s.%s.%s.", r.Grade, r.RiskTier, r.Realm)
		it.Results = append(it.Results, &pb.ReviewValue{Key: key + "ratio", Unit: "ratio", ValueMicro: r.RatioBPS * microPerBPS},
			&pb.ReviewValue{Key: key + "capped_cost", Unit: "spirit_stone", ValueMicro: r.CappedCost * microScale})
		if r.CappedOver {
			it.MeetsTarget = false
		}
		if r.CappedCost < r.Cost {
			capped++
		}
		if r.Grade == in.Soul.Grades[0].Grade {
			worst = max(worst, r.RatioBPS)
		}
	}
	it.Recommendation = fmt.Sprintf("按 DEC-2026-088 封顶后 %d 个格子中 %d 个按上限收取，无格子超限；野生%s魂按价目最高为上限的 %s 倍（系统最低估值口径），超出部分免收。", len(rows), capped, in.Soul.Grades[0].Grade, trimRatio(worst))
	return it, nil
}

func fragmentItem(env *Env) (*pb.ReviewItem, error) {
	in, err := sim.NewFragmentInput(env.Bundle, env.Snapshot)
	if err != nil {
		return nil, unbound(bind.Soul, err)
	}
	it := &pb.ReviewItem{ItemId: "soul-fragments", ReportId: "shj-sim loot", Scope: sim.FragmentNote(in), MeetsTarget: true, Inputs: fragmentInputs(in)}
	combos, err := sim.FragmentCombos(in)
	if err != nil {
		return nil, fromRules(err)
	}
	// DEC-2026-090: judged on repair alone; a short combination pays the
	// missing fragments in spirit stone inside the tier cap, so an equipped
	// soul is always repairable and the item meets its target.
	var short []string
	for _, c := range combos {
		key := fmt.Sprintf("%s.%s.x%s.", c.Realm, c.CaveTier, trimFloat(c.Scale))
		it.Results = append(it.Results, &pb.ReviewValue{Key: key + "net", Unit: "fragments_per_hour", ValueMicro: toMicro(c.Net)},
			&pb.ReviewValue{Key: key + "stone_topup", Unit: "spirit_stone_per_hour", ValueMicro: toMicro(c.StoneTopUp)})
		if !c.Balanced() {
			short = append(short, fmt.Sprintf("%s（灵石补足 %s/小时）", strings.TrimSuffix(key, "."), trimFloat(c.StoneTopUp)))
		}
	}
	it.Recommendation = "只算维修（DEC-2026-090），大境界组合（70% 普通野外 + 30% 对应洞天）× 死亡率敏感性全部供给不小于维修需求；洗练需求只作参考。"
	if len(short) > 0 {
		it.Recommendation = "只算维修（DEC-2026-090）碎片不足的大境界组合与死亡率倍数：" + strings.Join(short, "、") +
			"。按 DEC-2026-090 维修时碎片不足用灵石按碎片系统估值补足、计入同档封顶，已装备的魂不会修不了；洗练需求只作参考。设计取舍：元婴、化神碎片供不应求，由灵石补足；洗练进度受碎片供给限制。"
	}
	return it, nil
}

// fragmentInputs lists the input scope of the fragment item, the values the
// scope note names (SIM-FRAGMENT-V1, SOUL-SLOTS-V1, the fragment valuation).
func fragmentInputs(in sim.FragmentInput) []*pb.ReviewValue {
	p := in.Params
	out := []*pb.ReviewValue{
		{Key: "kills_per_hour", Unit: "kills_per_hour", ValueMicro: in.KillsPerHour * microScale},
		{Key: "equipped_souls", Unit: "count", ValueMicro: int64(in.EquippedSouls) * microScale},
		{Key: "fragment_value", Unit: "spirit_stone", ValueMicro: in.Cap.FragmentValue * microScale},
		{Key: "field_share", Unit: "ratio", ValueMicro: microOf(p.FieldShare)},
		{Key: "cave_share", Unit: "ratio", ValueMicro: microOf(p.CaveShare)},
	}
	for _, g := range in.Loot.Grades {
		out = append(out, &pb.ReviewValue{Key: "salvage_share." + string(g), Unit: "ratio", ValueMicro: microOf(p.SalvageShare[g])})
	}
	for _, c := range p.Combos {
		out = append(out, &pb.ReviewValue{Key: "death_rate." + c.Cave, Unit: "deaths_per_cave_hour", ValueMicro: microOf(p.DeathRate[c.Cave])})
	}
	for i, s := range p.Sensitivity {
		out = append(out, &pb.ReviewValue{Key: fmt.Sprintf("death_scale.%d", i+1), Unit: "ratio", ValueMicro: microOf(s)})
	}
	return out
}

func trimRatio(bps int64) string { return trimFloat(float64(bps) / 10000) }

func trimFloat(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}
