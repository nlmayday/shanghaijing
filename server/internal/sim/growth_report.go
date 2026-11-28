package sim

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// Growth is shj-sim growth (P0-D12; 06 §12.1; P0-G02 修为闭合与境界停留):
// node arrival days P10, P50 and P90 for every daily-hours and mode
// combination, with the analytic days of realm.DaysToReach beside the
// final node.
func Growth(in GrowthInput) (Report, error) {
	r := Report{Command: "growth"}
	n := in.Characters
	if n <= 0 {
		n = DefaultGrowthCharacters
	}
	r.Notes = []string{
		fmt.Sprintf("每个组合 %d 名虚拟角色；每天的有效小时在均值 ×(1 ± %s) 内均匀抽取（固定种子）。天数为到达该节点的那一天（从第 1 天起算）。", n, f64(float64(GrowthJitterBPS)/10000)),
		"模式：manual 纯手动在线；auto 先用当日自动战斗预算再手动；offline 手动加离线静修满额；offline_pass 再加月契；catchup 手动、晚开服 " + fmt.Sprint(CatchupLagDays) + " 天起步，服务器中位节点取每天 1.5 小时纯在线参考角色。",
		"修为全部经 realm.KillCultivation、AutoBattleYield、OfflineAccrual、CatchupBonus 计算；设计累计小时取 realm.StdMilliHoursToNext。",
	}
	for _, g := range in.Gaps {
		r.Notes = append(r.Notes, "待参数："+g)
	}
	sum := Section{Title: "化神圆满（节点 20）到达天数", Columns: []string{"scenario", "p10_days", "p50_days", "p90_days", "analytic_days"}}
	var details []Section
	for _, h := range GrowthDailyHours {
		for _, m := range AllGrowthModes {
			sc := GrowthScenario{DailyMilliHours: h, Mode: m}
			arr, err := GrowthArrivals(GrowthInput{Realm: in.Realm, Seed: in.Seed, Characters: n}, sc)
			if err != nil {
				return r, err
			}
			last := arr[len(arr)-1]
			analytic, err := analyticDays(in.Realm, sc, last.DesignStdMH)
			if err != nil {
				return r, err
			}
			sum.Rows = append(sum.Rows, []string{sc.name(), f64(last.P10), f64(last.P50), f64(last.P90), analytic})
			sec := Section{Title: "节点到达天数 " + sc.name(), Columns: []string{"node", "realm", "design_cum_std_hours", "p10_days", "p50_days", "p90_days"}}
			for _, a := range arr {
				sec.Rows = append(sec.Rows, []string{i64(int64(a.Node)), string(a.Realm), f64(float64(a.DesignStdMH) / 1000), f64(a.P10), f64(a.P50), f64(a.P90)})
			}
			details = append(details, sec)
		}
	}
	r.Sections = append([]Section{sum}, details...)
	return r, nil
}

// analyticDays is realm.DaysToReach for the modes the design table covers
// (06 §6 second table); "—" for auto and catchup.
func analyticDays(p realm.Params, sc GrowthScenario, target int64) (string, error) {
	plan := realm.DailyPlan{OnlineMilliHours: sc.DailyMilliHours}
	switch sc.Mode {
	case ModeManual:
	case ModeOffline:
		plan.Offline = true
	case ModeOfflinePass:
		plan.Offline, plan.Pass = true, true
	default:
		return "—", nil
	}
	d, err := realm.DaysToReach(p, plan, target)
	if err != nil {
		return "", err
	}
	return i64(int64(d)), nil
}
