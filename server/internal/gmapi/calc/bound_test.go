package calc

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// 04 §9.2: every active skill gets its mana cost from the unified formula,
// its budget coefficient C, cooldown and the §10.1 static efficiency; basic
// attacks are not listed.
func TestCalcSkillCostFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcSkillCostResponse
	mustOK(t)(doCall(t, s, "CalcSkillCost", &pb.CalcSkillCostRequest{}, &resp))
	if len(resp.GetSkills()) == 0 || resp.GetMeta().GetConfigHash() == "" {
		t.Fatalf("no skills: %+v", &resp)
	}
	for _, sk := range resp.GetSkills() {
		if sk.GetSkillId() == "qmj_a0" {
			t.Errorf("basic attack listed: %+v", sk)
		}
		if sk.GetCooldownMs() > 0 && (sk.GetMpCost() <= 0 || sk.GetEfficiencyMicro() < 0 || sk.GetFormulaText() == "") {
			t.Errorf("skill %+v", sk)
		}
	}
	var one pb.CalcSkillCostResponse
	mustOK(t)(doCall(t, s, "CalcSkillCost", &pb.CalcSkillCostRequest{SkillIds: []string{"qmj_s1"}}, &one))
	if len(one.GetSkills()) != 1 || one.GetSkills()[0].GetSkillId() != "qmj_s1" || one.GetSkills()[0].GetBudgetCoefficientFp() <= 0 {
		t.Fatalf("qmj_s1: %+v", &one)
	}
	if code, _ := doCall(t, s, "CalcSkillCost", &pb.CalcSkillCostRequest{SkillIds: []string{"nope"}}, &pb.CalcSkillCostResponse{}); code != 400 {
		t.Errorf("unknown skill: status %d, want 400", code)
	}
}

// 10 §10.1, 07 §10.1: elite equipment success at its configured chance,
// grades from the elite pool, and the luck comparison published.
func TestSimulateLootFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.SimulateLootResponse
	req := &pb.SimulateLootRequest{Ctx: &pb.CalcContext{Seed: 7}, MonsterRank: "ELITE", Node: 9, Samples: 2000, Luck: 50, CheckGenerationLegality: true}
	mustOK(t)(doCall(t, s, "SimulateLoot", req, &resp))
	if resp.GetSamples() != 2000 || resp.GetConfidenceBps() != 9900 || len(resp.GetEstimates()) == 0 || len(resp.GetLuck()) == 0 {
		t.Fatalf("simulate loot %+v", &resp)
	}
	var success *pb.ProbabilityEstimate
	for _, e := range resp.GetEstimates() {
		if e.GetMetricId() == "equip.success" {
			success = e
		}
		if e.GetTrials() > 0 && !e.GetWithinCi() {
			t.Errorf("estimate outside its interval: %+v", e)
		}
	}
	if success == nil || success.GetTheoreticalMicro() <= 0 {
		t.Fatalf("equip.success %+v", success)
	}
	// DEC-2026-090: the interval is the shj-sim loot one, Bonferroni over the
	// response's checks: n·p ± (z·√(n·p·(1−p)) + ½) with z = BonferroniZ(α, m).
	var m int64
	for _, e := range resp.GetEstimates() {
		if e.GetTrials() > 0 {
			m++
		}
	}
	p := float64(success.GetTheoreticalMicro()) / 1e6
	want := sim.BinomialCIZ(success.GetTrials(), success.GetHits(), p, sim.BonferroniZ(sim.FamilyAlpha, m))
	if d := success.GetCiHighMicro() - int64(math.Round(want.High*1e6)); d < -2 || d > 2 {
		t.Errorf("equip.success interval high %d, want %v (Bonferroni over %d checks)", success.GetCiHighMicro(), want.High, m)
	}
	if l := resp.GetLegality(); l.GetEquipmentIllegal() != 0 || l.GetEquipmentGenerated() == 0 {
		t.Errorf("legality %+v", l)
	}
	if code, _ := doCall(t, s, "SimulateLoot", &pb.SimulateLootRequest{MonsterRank: "NOPE", Node: 9, Samples: 10}, &pb.SimulateLootResponse{}); code != 400 {
		t.Errorf("unknown rank: status %d, want 400", code)
	}
}

// Playtest step 12: above the inline limit (200000) the sampling runs as a
// job up to one million; the result carries the samples and estimates.
func TestSimulateLootJobAboveInlineLimit(t *testing.T) {
	s := formalServer(t)
	req := &pb.SimulateLootRequest{Ctx: &pb.CalcContext{Seed: 1}, MonsterRank: "NORMAL", Node: 1, Samples: 200_001}
	var first pb.SimulateLootResponse
	mustOK(t)(doCall(t, s, "SimulateLoot", req, &first))
	if first.GetJob().GetJobId() == "" {
		t.Fatalf("200001 samples did not start a job: %+v", first.GetJob())
	}
	done := waitJobLong(t, s, first.GetJob().GetJobId()).GetLoot()
	if done.GetSamples() != 200_001 || len(done.GetEstimates()) == 0 || done.GetMeta().GetConfigHash() == "" {
		t.Fatalf("job result samples %d estimates %d meta %v", done.GetSamples(), len(done.GetEstimates()), done.GetMeta())
	}
	for _, n := range []int64{1_000_001, -1} {
		req.Samples = n
		if code, _ := doCall(t, s, "SimulateLoot", req, &pb.SimulateLootResponse{}); code != 400 {
			t.Errorf("%d samples: status %d, want 400", n, code)
		}
	}
}

// Playtest step 18: with the quest content items (B line expectation file
// until quest content is configured, as shj-sim ledger reads it) the 炼气
// quest sub-accounts occupy 42.75r per effective hour (00 §3.4).
// 配置快照测试 (P1-D21): the 42.75r is the expectation file's sum at this
// configuration.
func TestCalcRewardLedgerQuestOccupancy(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "rules", "econ", "testdata", "quest_occupancy.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	occ, err := sim.ParseQuestOccupancy(f)
	if err != nil {
		t.Fatal(err)
	}
	formal := formalServer(t)
	s := New(Config{Envs: formal.envs, Clock: formal.clock, QuestOccupancy: occ})
	var resp pb.CalcRewardLedgerResponse
	mustOK(t)(doCall(t, s, "CalcRewardLedger", &pb.CalcRewardLedgerRequest{RealmId: "lianqi"}, &resp))
	var used int64
	for _, l := range resp.GetLines() {
		if strings.HasPrefix(l.GetParentAccountId(), "BUD-QUEST") && l.GetResource() == pb.LedgerResource_LEDGER_RESOURCE_SPIRIT_STONE {
			used += l.GetUsedMicro()
			if !l.GetWithinCap() {
				t.Errorf("%s over its cap: %+v", l.GetAccountId(), l)
			}
		}
	}
	if used != 42_750_000 {
		t.Fatalf("quest sub-accounts used %d micro r, want 42.75r (%s)", used, configSnapshotHint)
	}
}

// configSnapshotHint marks a configuration snapshot expectation.
const configSnapshotHint = "配置快照测试：改配置时同步更新本期望"

// 00 §3–§3.4 at huashen (r = 4): sources cap 800r, the quest sub-accounts of
// the node 5–20 tier, BUD-ACHIEVE with 0 caps (DEC-2026-085).
// 配置快照测试 (P1-D21): the caps and used amounts are the master table's
// values in the current configuration.
func TestCalcRewardLedgerFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcRewardLedgerResponse
	mustOK(t)(doCall(t, s, "CalcRewardLedger", &pb.CalcRewardLedgerRequest{RealmId: "huashen"}, &resp))
	if resp.GetRealmRadicand() != 16 || resp.GetRealmId() != "huashen" {
		t.Fatalf("ledger %+v (%s)", &resp, configSnapshotHint)
	}
	line := func(id string, res pb.LedgerResource) *pb.LedgerLine {
		for _, l := range resp.GetLines() {
			if l.GetAccountId() == id && l.GetResource() == res {
				return l
			}
		}
		t.Fatalf("no %s %s line", id, res)
		return nil
	}
	stone := pb.LedgerResource_LEDGER_RESOURCE_SPIRIT_STONE
	if l := line("NORMAL", stone); l.GetCapMicro() != 600_000_000 || l.GetCapAbsoluteMicro() != 2_400_000_000 || l.GetUnit() != pb.LedgerUnit_LEDGER_UNIT_R {
		t.Errorf("NORMAL %+v (%s)", l, configSnapshotHint)
	}
	if l := line("STONE-SOURCES", stone); l.GetCapMicro() != 800_000_000 || l.GetUsedMicro() != 752_000_000 {
		t.Errorf("source total %+v (%s)", l, configSnapshotHint)
	}
	if l := line("CULT-QUEST", pb.LedgerResource_LEDGER_RESOURCE_CULTIVATION); l.GetCapMicro() != 60_000 || l.GetCapAbsoluteMicro() != 1_920_000_000 {
		t.Errorf("CULT-QUEST %+v (%s)", l, configSnapshotHint)
	}
	if l := line("QUEST-BOUNTY", stone); l.GetCapMicro() != 19_000_000 || l.GetParentAccountId() != "BUD-QUEST/CULT-QUEST" {
		t.Errorf("QUEST-BOUNTY %+v (%s)", l, configSnapshotHint)
	}
	if l := line("BUD-ACHIEVE", pb.LedgerResource_LEDGER_RESOURCE_MATERIAL); l.GetCapMicro() != 0 || l.GetUncapped() {
		t.Errorf("BUD-ACHIEVE %+v (%s)", l, configSnapshotHint)
	}
	// DEC-2026-085, 087: the equipment component has no cap; BUD-COMP is
	// outside the natural budget.
	if l := line("R-EQUIPMENT", pb.LedgerResource_LEDGER_RESOURCE_EQUIPMENT); !l.GetUncapped() || l.GetUnit() != pb.LedgerUnit_LEDGER_UNIT_PIECE || l.GetUsedMicro() != 3_000_000 {
		t.Errorf("equipment %+v (%s)", l, configSnapshotHint)
	}
	if l := line("BUD-COMP", stone); !l.GetOutsideNaturalBudget() || !l.GetUncapped() {
		t.Errorf("BUD-COMP %+v", l)
	}
	if code, _ := doCall(t, s, "CalcRewardLedger", &pb.CalcRewardLedgerRequest{RealmId: "nope"}, &pb.CalcRewardLedgerResponse{}); code != 400 {
		t.Errorf("unknown realm: status %d, want 400", code)
	}
}

// monster_rank 目录项必须是掉落层级（SimulateLoot 能接受的取值），而不是怪物模板的细分层级
// （NORMAL_MELEE 等）：工作台掉落页的下拉从这里取值。
func TestCatalogMonsterRankIsLootTier(t *testing.T) {
	s := formalServer(t)
	var cat pb.GetCatalogResponse
	mustOK(t)(doCall(t, s, "GetCatalog", &pb.GetCatalogRequest{}, &cat))
	has := map[string]bool{}
	var ranks []string
	for _, e := range cat.GetEntries() {
		if e.GetKind() == "monster_rank" {
			has[e.GetId()] = true
			ranks = append(ranks, e.GetId())
		}
	}
	for _, want := range []string{"NORMAL", "RARE", "ELITE", "CAVE_BOSS", "REGION_BOSS", "RAID_BOSS"} {
		if !has[want] {
			t.Errorf("目录缺掉落层级 %s：%v", want, ranks)
		}
	}
	for _, r := range ranks {
		var resp pb.SimulateLootResponse
		req := &pb.SimulateLootRequest{Ctx: &pb.CalcContext{Seed: 7}, MonsterRank: r, Node: 1, Samples: 100}
		mustOK(t)(doCall(t, s, "SimulateLoot", req, &resp))
	}
}
