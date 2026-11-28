package econ

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// loadTrade adds the tax, valuation, vendor and baseline parameters (P0-B14).
func loadTrade(t *testing.T, p *Params) {
	t.Helper()
	tp := TradeParams{}
	for _, r := range readRows(t, "testdata/trade.txt") {
		v := func(i int) int64 { return atoi(t, r[i]) }
		switch r[0] {
		case "trade_tax_rate_bps":
			tp.Tax.TradeRate = num.BPS(v(1))
		case "trade_tax_min":
			tp.Tax.TradeMin = v(1)
		case "transfer_tax_rate_bps":
			tp.Tax.TransferRate = num.BPS(v(1))
		case "transfer_tax_min":
			tp.Tax.TransferMin = v(1)
		case "region_tax_rate_bps":
			tp.Tax.RegionRate = num.BPS(v(1))
		case "region_tax_min":
			tp.Tax.RegionMin = v(1)
		case "region_right_valid_ms":
			tp.Tax.RegionRightValid = num.Millis(v(1))
		case "guild_share_bps":
			for i := 1; i < len(r); i++ {
				tp.Tax.GuildShareByCount = append(tp.Tax.GuildShareByCount, num.BPS(v(i)))
			}
		case "equip_value":
			tp.Valuation.Equipment = append(tp.Valuation.Equipment, GradeAmount{Grade: build.Grade(r[1]), Amount: v(2)})
		case "soul_value":
			tp.Valuation.Soul = append(tp.Valuation.Soul, GradeAmount{Grade: build.Grade(r[1]), Amount: v(2)})
		case "equip_grade_bps":
			tp.Baseline.EquipGrades = append(tp.Baseline.EquipGrades, GradeShare{Grade: build.Grade(r[1]), Share: num.BPS(v(2))})
		default:
			loadTradeScalar(t, &tp, r[0], v(1))
		}
	}
	p.Trade = tp
}

func loadTradeScalar(t *testing.T, tp *TradeParams, key string, v int64) {
	t.Helper()
	targets := map[string]*int64{
		"material_value_base": &tp.Valuation.MaterialBase, "soul_fragment_value": &tp.Valuation.SoulFragment,
		"set_or_unique_mult": &tp.Valuation.SetOrUniqueMult, "top_aptitude_mult": &tp.Valuation.TopAptitudeMult,
		"natural_limit_mult": &tp.Valuation.NaturalLimitMult,
		"vendor_base":        &tp.Vendor.Base, "vendor_min": &tp.Vendor.Min, "vendor_cap": &tp.Vendor.Cap,
		"kills_per_hour": &tp.Baseline.KillsPerHour, "normal_stone_min": &tp.Baseline.StoneMin,
		"normal_stone_max": &tp.Baseline.StoneMax,
	}
	bps := map[string]*num.BPS{
		"top_aptitude_min_bps": &tp.Valuation.TopAptitudeMin, "natural_limit_min_bps": &tp.Valuation.NaturalLimitMin,
		"enhance_invest_share_bps": &tp.Valuation.EnhanceInvestShare,
		"equip_drop_bps":           &tp.Baseline.EquipDrop, "material_drop_bps": &tp.Baseline.MaterialDrop,
		"soul_drop_bps": &tp.Baseline.SoulDrop,
	}
	if p, ok := targets[key]; ok {
		*p = v
		return
	}
	if p, ok := bps[key]; ok {
		*p = num.BPS(v)
		return
	}
	t.Fatalf("trade.txt: unknown key %s", key)
}
