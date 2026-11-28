package sim

import "fmt"

// economyRecoveryWindow is the stable-server window of the recovery rate
// (00 §3.3: 稳定服 30 日窗口).
const economyRecoveryWindow = 30

// Economy is shj-sim economy (P0-D14; 11 §11; 07_qa/02 §7.2; P0-G07): the
// 365-day skeleton's base scenario with the daily stone and asset ledgers.
func Economy(in EconomyInput) (Report, error) {
	sc := in.Scenario
	r := Report{Command: "economy", Notes: []string{
		fmt.Sprintf("场景 %s：%d 天，日活 %d，每人每天 %s 有效小时；每有效小时普通怪 %d 只（ECO-CYCLE-V1）、精英 %s 只；替换下来的装备 %s 挂市场。场景文件 server/internal/sim/scenarios/economy_%s.yaml。",
			sc.ID, sc.Days, sc.Players, f64(float64(sc.DailyMilliHours)/1000), in.Econ.Cycle.KillsPerHour, f64(float64(sc.ElitePerKiloHour)/1000), pctText(sc.ListShareBPS), sc.ID),
		"账本方程（11§11.1）：灵石存量_t = 存量_(t−1) + 系统铸币 − 系统消耗 − 系统回收税；资产存量_t = 存量_(t−1) + 天然掉落 + 打造产物 − 打造输入 − 分解 − 真实销毁。玩家间成交只转移所有权。每天的期末存量由全部角色的钱包与库存独立加总，与流水核对。",
		"骨架口径：掉落按 loot.ExpectedYield 的精确期望逐日取整（余数结转），每件装备的部位与品阶按 loot.GradePool 抽取；穿戴更好的装备、替换件挂市场或分解（forge.SalvageYield）；强化按 forge.EnhanceCost 逐级进行，单日灵石不超过钱包的强化份额（enhance_stone_share_bps）；市场按系统最低估值成交并收市场税。打造、重铸、商店、传送、维修与活动在 P5 补。",
	}}
	days, err := EconomyRun(in)
	if err != nil {
		return r, err
	}
	r.Sections = append(r.Sections, economySummary(days), stoneSection(days), assetSection(days))
	var mint, sink int64
	for _, d := range days[max(len(days)-economyRecoveryWindow, 0):] {
		mint, sink = mint+d.Stone.Mint, sink+d.Stone.Consume+d.Stone.Tax
	}
	if mint > 0 {
		r.Review = append(r.Review, fmt.Sprintf("最后 %d 天灵石回收率 %s（00§3.3 稳定服目标见主数值表）：P0 骨架只有强化与市场税两类消耗，角色强化满级后消耗归零；打造、重铸、维修、商店、传送在 P5 场景补齐后复核，不据此调参。",
			economyRecoveryWindow, fmtR(float64(sink)/float64(mint))))
	}
	return r, nil
}

func economySummary(days []EconomyDay) Section {
	s := Section{Title: "汇总", Columns: []string{"metric", "value"}}
	var mint, consume, tax, trades, closed int64
	var wMint, wSink int64
	for i, d := range days {
		mint, consume, tax, trades = mint+d.Stone.Mint, consume+d.Stone.Consume, tax+d.Stone.Tax, trades+d.Trades
		if d.Stone.Closed && d.Equipment.Closed && d.Material.Closed {
			closed++
		}
		if i >= len(days)-economyRecoveryWindow {
			wMint, wSink = wMint+d.Stone.Mint, wSink+d.Stone.Consume+d.Stone.Tax
		}
	}
	last := days[len(days)-1]
	ratio := func(a, b int64) string {
		if b == 0 {
			return "—"
		}
		return fmtR(float64(a) / float64(b))
	}
	s.Rows = [][]string{{"days", i64(int64(len(days)))}, {"ledger_closed_days", i64(closed)}, {"stone_minted", i64(mint)}, {"stone_consumed", i64(consume)},
		{"stone_tax", i64(tax)}, {"回收率（全程，消耗+税 ÷ 铸币）", ratio(consume+tax, mint)}, {"回收率（最后 30 天）", ratio(wSink, wMint)},
		{"trades", i64(trades)}, {"stone_stock_end", i64(last.Stone.Close)}, {"median_stone_end", i64(last.MedianStone)},
		{"equipment_stock_end", i64(last.Equipment.Close)}, {"material_stock_end", i64(last.Material.Close)}}
	return s
}

func stoneSection(days []EconomyDay) Section {
	s := Section{Title: "灵石账本（每日）", Columns: []string{"day", "open", "mint", "consume", "tax", "close", "closed", "min_balance", "median"}}
	for _, d := range days {
		x := d.Stone
		s.Rows = append(s.Rows, []string{fmt.Sprint(d.Day), i64(x.Open), i64(x.Mint), i64(x.Consume), i64(x.Tax), i64(x.Close), fmt.Sprint(x.Closed), i64(d.MinBalance), i64(d.MedianStone)})
	}
	return s
}

func assetSection(days []EconomyDay) Section {
	s := Section{Title: "资产账本（每日）", Columns: []string{"day", "kind", "open", "drops", "craft_out", "craft_in", "salvage", "destroy", "close", "closed"}}
	for _, d := range days {
		for _, a := range []AssetLedger{d.Equipment, d.Material} {
			s.Rows = append(s.Rows, []string{fmt.Sprint(d.Day), a.Kind, i64(a.Open), i64(a.Drops), i64(a.CraftOut), i64(a.CraftIn), i64(a.Salvage), i64(a.Destroy), i64(a.Close), fmt.Sprint(a.Closed)})
		}
	}
	return s
}
