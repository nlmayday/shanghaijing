package sim

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// Scenario assumptions of the fragment model (P0-G08 待核项“兽魂碎片的供
// 需”). They describe player behaviour, not game rules, and are printed in
// the report header; change them with the report, never in data/config.
var (
	// DeathRateScenarios are deaths per effective cave hour.
	DeathRateScenarios = []float64{0.1, 0.3, 0.6}
	// FragmentSalvageShare is the share of dropped souls a player salvages;
	// the rest are kept (and the top grades among them washed).
	FragmentSalvageShare = 0.8
	// FragmentEquippedSouls is how many affinity-tracked souls a player
	// wears into a cave.
	FragmentEquippedSouls = 2
)

// FragmentInput is the fragment supply and demand model's input: the
// configured drop, salvage, repair and wash rules plus the scenario.
type FragmentInput struct {
	Loot          loot.Params
	Soul          soul.Params
	KillsPerHour  int64
	DeathsPerHour float64
	SoulDropScale float64 // 1 = configured soul drop chance; 0 = no soul source
	SalvageShare  float64
	EquippedSouls int
}

// DefaultFragmentInput is the configured model at the middle death-rate
// scenario.
func DefaultFragmentInput(b bind.Bundle) FragmentInput {
	return FragmentInput{Loot: b.Loot.Params, Soul: b.Soul.Params, KillsPerHour: b.Econ.Params.Trade.Baseline.KillsPerHour,
		DeathsPerHour: DeathRateScenarios[len(DeathRateScenarios)/2], SoulDropScale: 1,
		SalvageShare: FragmentSalvageShare, EquippedSouls: FragmentEquippedSouls}
}

// FragmentFlow is one scene's fragments per effective hour.
type FragmentFlow struct {
	Scene           string
	DropsPerHour    float64
	TopDropsPerHour float64
	Supply          float64 // salvaged souls × fragments by grade (08 §14)
	Repair          float64 // deaths × worn souls × repair fragments of the cave's loss (08 §15)
	Wash            float64 // kept top souls × wash count × wash fragments (08 §13)
	Demand          float64
	Net             float64
}

// FragmentFlows lists the field and every cave tier for one scenario.
func FragmentFlows(in FragmentInput) ([]FragmentFlow, error) {
	p := in.Loot
	if len(p.Tiers) == 0 || len(p.Realms) == 0 {
		return nil, fmt.Errorf("sim: loot params empty")
	}
	tp := p.Tiers[0]
	realm := p.Realms[len(p.Realms)/2].Realm
	drops := float64(in.KillsPerHour) * float64(tp.SoulRolls) * tp.SoulChance.Float64() * in.SoulDropScale
	scenes := append([]string{""}, caveTiers(p)...)
	out := make([]FragmentFlow, 0, len(scenes))
	for _, cave := range scenes {
		w := soulWeights(p, loot.DeathEvent{CaveTier: cave})
		f := FragmentFlow{Scene: sceneName(cave), DropsPerHour: drops}
		for gi, g := range p.Grades {
			sh := share(w, gi)
			if sh == 0 {
				continue
			}
			salv, err := soul.Salvage(in.Soul, build.SoulInstance{Grade: g, SoulRealm: realm})
			if err != nil {
				return nil, err
			}
			f.Supply += drops * sh * in.SalvageShare * float64(salv.Fragments)
			if slices.Contains(in.Soul.Craft.WashGrades, g) {
				top := drops * sh
				f.TopDropsPerHour += top
				f.Wash += top * (1 - in.SalvageShare) * float64(in.Soul.Craft.WashMaxCount) * float64(in.Soul.Craft.WashFragments[g])
			}
		}
		rep, err := repairPerDeath(in, cave, w, realm)
		if err != nil {
			return nil, err
		}
		f.Repair = in.DeathsPerHour * float64(in.EquippedSouls) * rep
		f.Demand = f.Repair + f.Wash
		f.Net = f.Supply - f.Demand
		out = append(out, f)
	}
	return out, nil
}

// repairPerDeath is the fragments to repair one worn soul after one death
// in the cave: the soul is the pool's most common grade, the loss is the
// cave's affinity loss (no loss in the field), priced by soul.RepairCost.
func repairPerDeath(in FragmentInput, cave string, w []uint64, realm build.RealmID) (float64, error) {
	loss, ok := in.Soul.Craft.DeathLoss[cave]
	if cave == "" || !ok || loss == 0 || len(w) == 0 {
		return 0, nil
	}
	gi := 0
	for i, x := range w {
		if x > w[gi] {
			gi = i
		}
	}
	inst := build.SoulInstance{Grade: in.Loot.Grades[gi], SoulRealm: realm, Compatibility: in.Soul.Craft.Repair.Cap - loss}
	r, err := soul.RepairCost(in.Soul, inst, soul.CategoryWild, loss)
	if err != nil {
		return 0, err
	}
	return float64(r.Fragments), nil
}

func sceneName(cave string) string {
	if cave == "" {
		return "FIELD"
	}
	return "CAVE_" + cave
}

// fragmentSection runs the model for every death-rate scenario.
func fragmentSection(base FragmentInput) (Section, error) {
	s := Section{Title: "待核项：兽魂碎片供需（每有效小时，普通怪）",
		Columns: []string{"scene", "deaths_per_hour", "soul_drops", "supply", "repair", "wash", "demand", "net", "verdict"}}
	for _, d := range DeathRateScenarios {
		in := base
		in.DeathsPerHour = d
		rows, err := FragmentFlows(in)
		if err != nil {
			return s, err
		}
		for _, f := range rows {
			verdict := "供大于求"
			if f.Net < 0 {
				verdict = "供不应求"
			}
			s.Rows = append(s.Rows, []string{f.Scene, strconv.FormatFloat(d, 'f', -1, 64), f64(f.DropsPerHour), f64(f.Supply), f64(f.Repair), f64(f.Wash), f64(f.Demand), f64(f.Net), verdict})
		}
	}
	return s, nil
}

// FragmentNote states the model for the report.
func FragmentNote() string {
	return fmt.Sprintf("碎片供需口径：每有效小时普通怪击杀掉魂（普通怪掉魂率 × 击杀数）按场景品阶池分品阶，分解 %s 的掉落（soul.Salvage）为供给；"+
		"需求为洞天死亡 × 佩戴 %d 只受契合影响的魂 × 该洞天契合扣减的维修碎片（soul.RepairCost，魂取品阶池最常见品阶）加保留下来的可洗练品阶魂 × 洗练次数上限 × 洗练碎片。"+
		"死亡率情景 %v 次/有效小时是假设，不是配置。", f64(FragmentSalvageShare), FragmentEquippedSouls, DeathRateScenarios)
}

func fragmentReview(s Section) []string {
	short := 0
	var lowest []string
	low := strconv.FormatFloat(DeathRateScenarios[0], 'f', -1, 64)
	for _, r := range s.Rows {
		if r[len(r)-1] == "供不应求" {
			short++
			if r[1] == low {
				lowest = append(lowest, r[0])
			}
		}
	}
	return []string{fmt.Sprintf("待核项“兽魂碎片的供需”：%d 个场景×死亡率组合中 %d 个供不应求；最低死亡率 %s 次/小时下仍供不应求的场景 %v（详见碎片供需表，口径见报告头）。建议交主持人裁决碎片来源（精英、首领掉魂计入，碎片商店）或维修碎片数。", len(s.Rows), short, low, lowest)}
}
