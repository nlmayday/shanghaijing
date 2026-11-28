package sim

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

func caveRisk(in RepairCapInput, cave string) (bind.CaveSoulRisk, bool) {
	for _, c := range in.Caves {
		if c.Tier == cave {
			return c, true
		}
	}
	return bind.CaveSoulRisk{}, false
}

const (
	fragmentComboTitle = "待核项：兽魂碎片供需——大境界组合判定（每有效小时）"
	fragmentSceneTitle = "兽魂碎片供需——单场景参考（只作参考，不作判定）"
)

// fragmentSections are the combination verdict table and the single-scene
// reference table.
func fragmentSections(in FragmentInput) ([]Section, error) {
	combos, err := FragmentCombos(in)
	if err != nil {
		return nil, err
	}
	main := Section{Title: fragmentComboTitle, Columns: []string{"combo", "realm", "cave", "death_scale", "cave_deaths_per_hour", "worn_grade",
		"field_supply", "cave_supply", "supply", "repair", "repair_list", "wash", "demand", "net", "verdict", "xian_shen_repair_fragments_to_balance"}}
	for _, c := range combos {
		main.Rows = append(main.Rows, []string{comboName(c), string(c.Realm), c.CaveTier, f64(c.Scale), f64(c.Cave.DeathsPerHour), string(c.Cave.WornGrade),
			f64(c.Field.Supply), f64(c.Cave.Supply), f64(c.Supply), f64(c.Repair), f64(c.RepairList), f64(c.Wash), f64(c.Demand), f64(c.Net), verdict(c.Net), cutText(c)})
	}
	ref := Section{Title: fragmentSceneTitle, Columns: []string{"row", "scene", "realm", "death_scale", "deaths_per_hour", "worn_grade", "supply", "repair", "wash", "demand", "net", "verdict"}}
	for _, s := range in.Params.Sensitivity {
		for i, rc := range in.Params.Combos {
			x := in
			x.Realm, x.DeathScale = rc.Realm, s
			flows, err := FragmentFlows(x)
			if err != nil {
				return nil, err
			}
			for _, f := range flows {
				// Each cave at the realm whose combination uses it; the field once.
				if (f.Scene == sceneName("") && i == 0) || f.Scene == sceneName(rc.Cave) {
					ref.Rows = append(ref.Rows, sceneRow(f, s))
				}
			}
		}
	}
	return []Section{main, ref}, nil
}

func sceneRow(f FragmentFlow, s float64) []string {
	return []string{fmt.Sprintf("%s %s ×%s", f.Scene, f.Realm, f64(s)), f.Scene, string(f.Realm), f64(s), f64(f.DeathsPerHour), string(f.WornGrade),
		f64(f.Supply), f64(f.Repair), f64(f.Wash), f64(f.Demand), f64(f.Net), verdict(f.Net)}
}

func comboName(c FragmentCombo) string {
	return fmt.Sprintf("%s %s ×%s", c.Realm, c.CaveTier, f64(c.Scale))
}

func verdict(net float64) string {
	if net < 0 {
		return "供不应求"
	}
	return "供给不小于需求"
}

func cutText(c FragmentCombo) string {
	switch {
	case c.Balanced():
		return "不需要"
	case c.CutOK:
		return "≤" + strconv.FormatInt(c.CutTo, 10)
	default:
		return "降到 0 仍不够（净值 " + f64(c.NetAtZero) + "）"
	}
}

// FragmentNote states the model and its assumptions for the report.
func FragmentNote(in FragmentInput) string {
	p := in.Params
	var sal []string
	for _, g := range in.Loot.Grades {
		sal = append(sal, fmt.Sprintf("%s %s", g, f64(p.SalvageShare[g])))
	}
	var combos []string
	for _, c := range p.Combos {
		combos = append(combos, fmt.Sprintf("%s→%s", c.Realm, c.Cave))
	}
	return fmt.Sprintf("碎片供需口径（DEC-2026-088 补充）：每有效小时普通怪击杀掉魂按场景品阶池分品阶，按品阶分解比例（%s）分解为供给；"+
		"需求为洞天死亡 × 佩戴 %d 只会掉契合度的魂（配置构筑槽数，SOUL-SLOTS-V1）× 该洞天契合扣减的维修碎片（soul.CappedRepairCost，按系统最低估值与该洞天掉魂率封顶；魂取品阶池最常见品阶、不低于洞天最低资格品阶），"+
		"加保留下来的可洗练品阶魂 × 洗练次数上限 × 洗练碎片。判定按大境界典型玩法组合：%s 普通野外 + %s 对应洞天（%s），死亡率 黄 %s、玄 %s、地 %s、天 %s 次/有效洞天小时，另跑 ×%s、×%s 敏感性；单场景表只作参考。"+
		"死亡率、分解比例与组合占比是玩家行为假设，不是规则，取自仿真参数集 SIM-FRAGMENT-V1。",
		strings.Join(sal, "、"), in.EquippedSouls, f64(p.FieldShare), f64(p.CaveShare), strings.Join(combos, "、"),
		f64(p.DeathRate["HUANG"]), f64(p.DeathRate["XUAN"]), f64(p.DeathRate["DI"]), f64(p.DeathRate["TIAN"]), f64(p.Sensitivity[0]), f64(p.Sensitivity[len(p.Sensitivity)-1]))
}

func fragmentReview(s Section) []string {
	var short, cuts []string
	for _, r := range s.Rows {
		if r[14] == "供不应求" {
			short = append(short, r[0])
			cuts = append(cuts, fmt.Sprintf("%s：%s", r[0], r[15]))
		}
	}
	if len(short) == 0 {
		return []string{fmt.Sprintf("待核项“兽魂碎片的供需”：%d 个大境界组合×死亡率敏感性全部供给不小于维修与洗练需求。", len(s.Rows))}
	}
	return []string{fmt.Sprintf("待核项“兽魂碎片的供需”：%d 个大境界组合×死亡率敏感性中 %d 个供不应求：%v。仙、神品每档维修碎片需降到（两者同降到不超过该值）：%s。建议交主持人裁决。",
		len(s.Rows), len(short), short, strings.Join(cuts, "；"))}
}
