package sim

import (
	"fmt"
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
		"field_supply", "cave_supply", "supply", "repair", "repair_list", "net", "verdict", "stone_topup_per_hour", "wash_reference", "net_with_wash_reference"}}
	for _, c := range combos {
		main.Rows = append(main.Rows, []string{comboName(c), string(c.Realm), c.CaveTier, f64(c.Scale), f64(c.Cave.DeathsPerHour), string(c.Cave.WornGrade),
			f64(c.Field.Supply), f64(c.Cave.Supply), f64(c.Supply), f64(c.Repair), f64(c.RepairList), f64(c.Net), verdict(c.Net), f64(c.StoneTopUp), f64(c.Wash), f64(c.NetWithWash)})
	}
	ref := Section{Title: fragmentSceneTitle, Columns: []string{"row", "scene", "realm", "death_scale", "deaths_per_hour", "worn_grade", "supply", "repair", "net", "verdict", "wash_reference"}}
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
		f64(f.Supply), f64(f.Repair), f64(f.Net), verdict(f.Net), f64(f.Wash)}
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
		"碎片够不够只按维修判（DEC-2026-090）：洗练是可选追求、快慢由供给决定，保留下来的可洗练品阶魂 × 洗练次数上限 × 洗练碎片只列作参考，不计入判定；维修时碎片不足的差额按碎片系统估值 %d 灵石/份用灵石补足、计入同档封顶（soul.PayRepair），stone_topup_per_hour 为补足所需灵石。判定按大境界典型玩法组合：%s 普通野外 + %s 对应洞天（%s），死亡率 黄 %s、玄 %s、地 %s、天 %s 次/有效洞天小时，另跑 ×%s、×%s 敏感性；单场景表只作参考。"+
		"死亡率、分解比例与组合占比是玩家行为假设，不是规则，取自仿真参数集 SIM-FRAGMENT-V1。",
		strings.Join(sal, "、"), in.EquippedSouls, in.Cap.FragmentValue, f64(p.FieldShare), f64(p.CaveShare), strings.Join(combos, "、"),
		f64(p.DeathRate["HUANG"]), f64(p.DeathRate["XUAN"]), f64(p.DeathRate["DI"]), f64(p.DeathRate["TIAN"]), f64(p.Sensitivity[0]), f64(p.Sensitivity[len(p.Sensitivity)-1]))
}

func fragmentReview(s Section) []string {
	var short []string
	for _, r := range s.Rows {
		if r[12] == "供不应求" {
			short = append(short, fmt.Sprintf("%s（缺 %s 份/小时，灵石补足 %s/小时）", r[0], strings.TrimPrefix(r[11], "-"), r[13]))
		}
	}
	if len(short) == 0 {
		return []string{fmt.Sprintf("待核项“兽魂碎片的供需”：%d 个大境界组合×死亡率敏感性全部供给不小于维修需求（只算维修，DEC-2026-090）。", len(s.Rows))}
	}
	return []string{fmt.Sprintf("待核项“兽魂碎片的供需”：只算维修（DEC-2026-090），%d 个大境界组合×死亡率敏感性中 %d 个碎片不足：%s。按 DEC-2026-090 维修时碎片不足用灵石按碎片系统估值补足、计入同档封顶，已装备的魂不会修不了；洗练需求只作参考。",
		len(s.Rows), len(short), strings.Join(short, "；"))}
}
