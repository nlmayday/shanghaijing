package bind

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
)

var lootTestdata = filepath.Join("..", "..", "rules", "loot", "testdata")

// poolKey compares A-line pool IDs (CAVE_HUANG) with configuration row IDs
// (cave-huang, cave_huang).
func poolKey(id string) string { return strings.ToUpper(configKey(id)) }

// The loot package binds from the formal configuration; the luck rule set
// LUCK-EQUIP-V1 is not entered yet, so the binding reports the missing set
// and everything else is checked against the A line's files (P0-D11, loot).
func TestLootBindsFromFormalConfig(t *testing.T) {
	snap := formalSnapshot(t)
	b := Bind(snap)
	p := b.Loot.Params
	if err := b.Err(Loot); err != nil {
		if !errors.Is(err, ErrMissingParam) {
			t.Fatalf("loot: %v", err)
		}
		// 标注：LUCK-EQUIP-V1 等数据线录入（D.md 他方请求）。
		t.Logf("loot binding waits for data: %v", err)
		c := &bctx{src: snap}
		p, err = bindLoot(c)
		if !errors.Is(err, ErrMissingParam) {
			t.Fatalf("direct binding: %v", err)
		}
	}
	var death struct {
		Params struct {
			Tiers []struct {
				Tier       string `json:"tier"`
				EquipRolls int    `json:"equip_rolls"`
				EquipBPS   int64  `json:"equip_bps"`
				SoulBPS    int64  `json:"soul_bps"`
				MatBPS     int64  `json:"material_bps"`
				MatQty     int64  `json:"material_qty"`
				Mult       int64  `json:"multiplier"`
				Shared     bool   `json:"shared_pool"`
			} `json:"tiers"`
		} `json:"params"`
	}
	readJSON(t, filepath.Join(lootTestdata, "death.json"), &death)
	for _, w := range death.Params.Tiers {
		var got *loot.TierProfile
		for i := range p.Tiers {
			if string(p.Tiers[i].Tier) == w.Tier {
				got = &p.Tiers[i]
			}
		}
		if got == nil {
			t.Errorf("tier %s missing", w.Tier)
			continue
		}
		if got.EquipRolls != w.EquipRolls || int64(got.EquipChance) != w.EquipBPS || int64(got.SoulChance) != w.SoulBPS || int64(got.MaterialChance) != w.MatBPS ||
			got.MaterialQty != w.MatQty || got.Multiplier != w.Mult || got.SharedPool != w.Shared {
			t.Errorf("tier %s = %+v, want %+v", w.Tier, *got, w)
		}
	}
	var pools struct {
		Pools []struct {
			ID      string   `json:"id"`
			Weights []uint64 `json:"weights"`
		} `json:"quality_pools"`
		Select []struct {
			Cave string `json:"cave"`
			Tier string `json:"tier"`
		} `json:"pool_select"`
		TopGrades []string `json:"top_grades"`
	}
	readJSON(t, filepath.Join(lootTestdata, "pools.json"), &pools)
	byID := map[string][]uint64{}
	for _, q := range p.QualityPools {
		byID[poolKey(q.ID)] = q.Weights
	}
	aliases := map[string]string{"RAID_BOSS": "RAID_BOSS"}
	for _, w := range pools.Pools {
		key := w.ID
		if a, ok := aliases[key]; ok {
			key = a
		}
		if got := byID[key]; len(got) != len(w.Weights) || !equalUints(got, w.Weights) {
			t.Errorf("pool %s = %v, want %v", w.ID, got, w.Weights)
		}
	}
	if len(p.PoolSelect) != len(pools.Select) || len(p.TopGrades) != len(pools.TopGrades) {
		t.Errorf("pool select %d (want %d), top grades %v (want %v)", len(p.PoolSelect), len(pools.Select), p.TopGrades, pools.TopGrades)
	}
	if len(p.Monsters) != 43 || len(p.Regions) != 4 || len(p.SetSources) == 0 || p.Replace.SetChance != 1000 {
		t.Errorf("monsters %d regions %d set sources %d replace %+v", len(p.Monsters), len(p.Regions), len(p.SetSources), p.Replace)
	}
	probe := p
	probe.Luck = loot.LuckRule{Boosted: "bao", Donor: "fan"}
	if err := probe.Validate(); err != nil {
		t.Errorf("everything but the luck rule must validate: %v", err)
	}
}

func equalUints(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// The pk package binds from the formal configuration and agrees with the A
// line's pk.json (P0-D11, pk).
func TestPKBindsFromFormalConfig(t *testing.T) {
	b := Bind(formalSnapshot(t))
	if err := b.Err(PK); err != nil {
		t.Fatalf("pk: %v", err)
	}
	p := b.PK.Params
	var fx struct {
		Params struct {
			AttackPoints int64 `json:"attack_points"`
			AttackWindow int64 `json:"attack_window_ms"`
			KillPoints   int64 `json:"kill_points"`
			Step         int64 `json:"realm_gap_step_bps"`
			Cap          int64 `json:"realm_gap_cap_bps"`
			Tiers        []struct {
				Min     int64  `json:"min"`
				Status  string `json:"status"`
				Penalty int64  `json:"penalty_bps"`
				Cap     int64  `json:"cap_units"`
				Soul    int64  `json:"soul_drop_bps"`
			} `json:"tiers"`
			Decay map[string]int64 `json:"decay"`
		} `json:"params"`
	}
	readJSON(t, filepath.Join("..", "..", "rules", "pk", "testdata", "pk.json"), &fx)
	w := fx.Params
	if p.AttackPoints != w.AttackPoints || int64(p.AttackWindow) != w.AttackWindow || p.KillPoints != w.KillPoints ||
		int64(p.RealmGapStep) != w.Step || int64(p.RealmGapCap) != w.Cap || len(p.Tiers) != len(w.Tiers) {
		t.Fatalf("pk %+v, want %+v", p, w)
	}
	for i, wt := range w.Tiers {
		g := p.Tiers[i]
		if g.Min != wt.Min || g.Status != wt.Status || int64(g.Penalty) != wt.Penalty || g.CapUnits != wt.Cap || int64(g.SoulDrop) != wt.Soul {
			t.Errorf("tier %d = %+v, want %+v", i, g, wt)
		}
	}
	d := p.Decay
	if int64(d.Interval) != w.Decay["interval_ms"] || int64(d.Quiet) != w.Decay["quiet_ms"] || d.Amount != w.Decay["amount"] ||
		d.DailyCap != w.Decay["daily_cap"] || d.HuntAmount != w.Decay["hunt_amount"] || int64(d.HuntDaily) != w.Decay["hunt_daily"] {
		t.Errorf("decay %+v, want %v", d, w.Decay)
	}
	if res := pk.TierOf(p, 850); res.Status != "HEAVY" {
		t.Errorf("sin tier of 850 = %+v", res)
	}
}

// The econ package binds taxes and valuation from the formal configuration;
// budget accounts, stone sources and cycle parameters are not entered, so
// the full binding reports them missing (P0-D11, econ).
func TestEconBindsFromFormalConfig(t *testing.T) {
	snap := formalSnapshot(t)
	b := Bind(snap)
	if err := b.Err(Econ); !errors.Is(err, ErrMissingParam) {
		t.Fatalf("econ: %v, want ErrMissingParam until budgets are entered", err)
	}
	p, gaps, err := EconTrade(snap)
	if err != nil {
		t.Fatal(err)
	}
	tx := p.Trade.Tax
	if tx.TradeRate != 500 || tx.TransferRate != 500 || tx.RegionRate != 800 || len(tx.GuildShareByCount) != 4 || tx.RegionRightValid != 604800000 {
		t.Errorf("tax %+v", tx)
	}
	v := p.Trade.Valuation
	if len(v.Equipment) != 5 || v.Equipment[0].Amount != 20 || len(v.Soul) != 5 || v.SoulFragment != 40 || v.NaturalLimitMult != 10 || v.TopAptitudeMin != 13000 {
		t.Errorf("valuation %+v", v)
	}
	if len(p.Realms) != 5 || p.Realms[4].FirstNode != 17 || p.Realms[4].LastNode != 20 {
		t.Errorf("realms %+v", p.Realms)
	}
	if len(gaps) == 0 {
		t.Error("vendor price gap not reported")
	}
}
