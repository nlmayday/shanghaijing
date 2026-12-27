package bind

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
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
	// All 43 templates (40 region monsters, 3 team bosses): m101–m103 left the
	// empty P1 placeholder in P2-D04 and are active, the rest are still
	// drafts read as simulation inputs; only the dev training monster stays
	// on the placeholder and drops nothing (DEC-2026-135②). The tutorial fox
	// m101_tut (ISS-330) is the 44th, on the tutorial profile. The P2-D19
	// personal units m106_sq105 and m104_sq106 are the 45th and 46th (their
	// death settles no kill, so the profile is never rolled).
	if len(p.Monsters) != 46 || len(p.Regions) != 4 || len(p.SetSources) == 0 || p.Replace.SetChance != 3000 {
		t.Errorf("monsters %d regions %d set sources %d replace %+v", len(p.Monsters), len(p.Regions), len(p.SetSources), p.Replace)
	}
	probe := p
	probe.Luck = loot.LuckRule{Boosted: "bao", Donor: "fan"}
	if err := probe.Validate(); err != nil {
		t.Errorf("everything but the luck rule must validate: %v", err)
	}
}

// ISS-116: set/sources rows keep their variant, so the field-event version
// of t03 carries uni_sword_soul and the instance version does not.
func TestLootSourcesKeepVariant(t *testing.T) {
	b := Bind(formalSnapshot(t))
	if err := b.Err(Loot); err != nil {
		t.Fatalf("loot: %v", err)
	}
	p := b.Loot.Params
	got := map[loot.Variant][]build.UniqueID{}
	for _, u := range p.UniqueSources {
		if u.Source == "t03" {
			got[u.Variant] = u.Uniques
		}
	}
	if !slices.Contains(got[loot.VariantFieldEvent], "uni_sword_soul") || slices.Contains(got[loot.VariantInstance], "uni_sword_soul") || len(got[loot.VariantInstance]) == 0 {
		t.Errorf("t03 unique sources by variant %v", got)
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
	if err := b.Err(Econ); err != nil {
		t.Fatalf("econ: %v", err)
	}
	checkEconLedger(t, b.Econ.Params)
	p, _, err := EconTrade(snap)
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
	if vd := p.Trade.Vendor; vd.Base != 2 || vd.Min != 1 || vd.Cap != 2 {
		t.Errorf("vendor %+v, want base 2 min 1 cap 2 (24§7.1, DEC-2026-044)", vd)
	}
}

// checkEconLedger compares the bound reward ledger and cycle parameters with
// the B line's files (rules/econ/testdata/ledger.txt, cycle.txt).
func checkEconLedger(t *testing.T, p econ.Params) {
	t.Helper()
	var capR, expR int64
	for _, s := range p.StoneSources {
		capR += s.CapR
		expR += s.ExpectedR
	}
	if len(p.StoneSources) != 5 || capR != 800 || expR != 752 || p.NormalCultivationShare != 7500 {
		t.Errorf("stone sources %+v, normal share %d", p.StoneSources, p.NormalCultivationShare)
	}
	if len(p.CultAccounts) != 7 || p.QuestBudget != "BUD-QUEST/CULT-QUEST" || p.MaterialPoolCapMilli != 4000 {
		t.Errorf("accounts %+v quest budget %q pool %d", p.CultAccounts, p.QuestBudget, p.MaterialPoolCapMilli)
	}
	if len(p.QuestTiers) != 2 || p.QuestTiers[1].FromNode != 5 || len(p.QuestTiers[1].Subs) != 5 ||
		!slices.Contains(p.QuestTiers[1].Subs, econ.QuestSub{ID: "QUEST-BOUNTY", StoneR: 19, Cult: 375, MaterialMilli: 1500}) ||
		!slices.Contains(p.QuestTiers[0].Subs, econ.QuestSub{ID: "RESERVE", StoneR: 12, Cult: 50, MaterialMilli: 500, Reserve: true}) {
		t.Errorf("quest tiers %+v", p.QuestTiers)
	}
	if len(p.Realms) != 5 || p.Realms[4].StayMilliHours != 50000 ||
		p.RVector != (econ.RVectorParams{CultivationShare: 7500, Minutes: 10, StoneR: 100, MaterialMilli: 5000, EquipmentMilli: 500}) {
		t.Errorf("realms %+v, R vector %+v", p.Realms, p.RVector)
	}
	// 25 §1: QR-L/S/E/F as shares of R_i (P2-B14); 25 §3.1: QS-A/B/C (P2-D17).
	if len(p.QuestPackages) != 7 ||
		!slices.Contains(p.QuestPackages, econ.QuestPackage{ID: "QR-L", CultivationBPS: 1500, StoneBPS: 1500, MaterialBPS: 1500}) ||
		!slices.Contains(p.QuestPackages, econ.QuestPackage{ID: "QR-E", CultivationBPS: 1000, StoneBPS: 1000}) ||
		!slices.Contains(p.QuestPackages, econ.QuestPackage{ID: "QR-F", CultivationBPS: 2500, StoneBPS: 2500, MaterialBPS: 2500}) ||
		!slices.Contains(p.QuestPackages, econ.QuestPackage{ID: "QS-A", CultivationBPS: 1200, StoneBPS: 1200}) ||
		!slices.Contains(p.QuestPackages, econ.QuestPackage{ID: "QS-C", CultivationBPS: 800, StoneBPS: 800}) {
		t.Errorf("quest packages %+v", p.QuestPackages)
	}
	c := p.Cycle
	if c.MaterialExpected != 42 || c.StonePerMaterial != 12 || c.EnhanceStoneShare != 6000 || len(c.Audits) != 5 ||
		len(c.Redlines) != 3 || c.Stays["zhuji"] != 12000 || c.TargetProbability != 9000 {
		t.Errorf("cycle %+v", c)
	}
	if len(c.Targets) != 2 || c.Targets[0].P50 != 30000 || c.Targets[1].P50 != 120000 {
		t.Errorf("targets %+v", c.Targets)
	}
	if r, err := econ.Ledger(p, "huashen"); err != nil || r.StoneCapR != 800 {
		t.Errorf("ledger huashen %+v: %v", r, err)
	}
}
