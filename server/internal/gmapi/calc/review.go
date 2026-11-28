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
	it := &pb.ReviewItem{ItemId: "soul-fragments", ReportId: "shj-sim loot", Scope: sim.FragmentNote(in), MeetsTarget: true}
	combos, err := sim.FragmentCombos(in)
	if err != nil {
		return nil, fromRules(err)
	}
	var short []string
	for _, c := range combos {
		key := fmt.Sprintf("%s.%s.x%s.net", c.Realm, c.CaveTier, trimFloat(c.Scale))
		it.Results = append(it.Results, &pb.ReviewValue{Key: key, Unit: "fragments_per_hour", ValueMicro: toMicro(c.Net)})
		if !c.Balanced() {
			it.MeetsTarget = false
			cut := "降到 0 仍不够"
			if c.CutOK {
				cut = fmt.Sprintf("仙、神品每档维修碎片降到 %d 可平衡", c.CutTo)
			}
			short = append(short, key+"（"+cut+"）")
		}
	}
	it.Recommendation = "大境界组合（70% 普通野外 + 30% 对应洞天）× 死亡率敏感性全部供给不小于需求。"
	if len(short) > 0 {
		it.Recommendation = "供不应求的大境界组合与死亡率倍数：" + strings.Join(short, "、") + "。建议主持人裁决碎片来源或维修碎片数。"
	}
	return it, nil
}

func trimRatio(bps int64) string { return trimFloat(float64(bps) / 10000) }

func trimFloat(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}
