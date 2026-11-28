package realm

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func loadParams(t *testing.T) Params {
	t.Helper()
	p := loadCore(t)
	kv := keyValues(t, "cultivation.txt")
	n := func(k string) int64 {
		v, ok := kv[k]
		if !ok {
			t.Fatalf("cultivation.txt: missing %s", k)
		}
		return atoi(t, v)
	}
	mode := func(k string) num.Rounding {
		m, err := num.ParseRounding(kv[k])
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		return m
	}
	p.Cultivation = CultivationParams{
		KillsPerStdHour: n("kills_per_std_hour"),
		NormalKillShare: num.BPS(n("normal_kill_share_bps")),
		Rounding:        mode("cultivation_rounding"),
		Catchup: CatchupParams{
			PerNode: num.BPS(n("catchup_per_node_bps")), Cap: num.BPS(n("catchup_cap_bps")),
			MinNodeDiff: int(n("catchup_min_node_diff")),
		},
		PassMultiplier: num.RatioFP(n("pass_multiplier_fp")),
		Offline: OfflineParams{
			Rate: num.BPS(n("offline_rate_bps")), DailyCapStd: num.Millis(n("offline_daily_cap_std_ms")),
			PassDailyCapStd: num.Millis(n("offline_pass_daily_cap_std_ms")),
		},
		Auto: AutoBattleParams{
			DailyBudget: num.Millis(n("auto_daily_budget_ms")), Tick: num.Millis(n("auto_tick_ms")),
			Cultivation: num.BPS(n("auto_cultivation_bps")), StoneMaterial: num.BPS(n("auto_stone_material_bps")),
			EquipDraw: num.BPS(n("auto_equip_draw_bps")),
		},
		Switch: SwitchParams{
			StdStonePerHour: n("switch_std_stone_per_hour"), Minutes: n("switch_minutes"),
			Cooldown: num.Millis(n("switch_cooldown_ms")), Rounding: mode("switch_rounding"),
		},
		Accounts: Accounts{
			Kill: AccountID(kv["account_kill"]), Quest: AccountID(kv["account_quest"]),
			Catchup: AccountID(kv["account_catchup"]), Pass: AccountID(kv["account_pass"]),
			Offline: AccountID(kv["account_offline"]), Auto: AccountID(kv["account_auto"]),
		},
	}
	return p
}
