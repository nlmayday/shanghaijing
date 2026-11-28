package calc

import (
	"math"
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

// 00 §3–§3.4 at huashen (r = 4): sources cap 800r, the quest sub-accounts of
// the node 5–20 tier, BUD-ACHIEVE with 0 caps (DEC-2026-085).
func TestCalcRewardLedgerFormal(t *testing.T) {
	s := formalServer(t)
	var resp pb.CalcRewardLedgerResponse
	mustOK(t)(doCall(t, s, "CalcRewardLedger", &pb.CalcRewardLedgerRequest{RealmId: "huashen"}, &resp))
	if resp.GetRealmRadicand() != 16 || resp.GetRealmId() != "huashen" {
		t.Fatalf("ledger %+v", &resp)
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
		t.Errorf("NORMAL %+v", l)
	}
	if l := line("STONE-SOURCES", stone); l.GetCapMicro() != 800_000_000 || l.GetUsedMicro() != 752_000_000 {
		t.Errorf("source total %+v", l)
	}
	if l := line("CULT-QUEST", pb.LedgerResource_LEDGER_RESOURCE_CULTIVATION); l.GetCapMicro() != 60_000 || l.GetCapAbsoluteMicro() != 1_920_000_000 {
		t.Errorf("CULT-QUEST %+v", l)
	}
	if l := line("QUEST-BOUNTY", stone); l.GetCapMicro() != 19_000_000 || l.GetParentAccountId() != "BUD-QUEST/CULT-QUEST" {
		t.Errorf("QUEST-BOUNTY %+v", l)
	}
	if l := line("BUD-ACHIEVE", pb.LedgerResource_LEDGER_RESOURCE_MATERIAL); l.GetCapMicro() != 0 || l.GetUncapped() {
		t.Errorf("BUD-ACHIEVE %+v", l)
	}
	// DEC-2026-085, 087: the equipment component has no cap; BUD-COMP is
	// outside the natural budget.
	if l := line("R-EQUIPMENT", pb.LedgerResource_LEDGER_RESOURCE_EQUIPMENT); !l.GetUncapped() || l.GetUnit() != pb.LedgerUnit_LEDGER_UNIT_PIECE || l.GetUsedMicro() != 3_000_000 {
		t.Errorf("equipment %+v", l)
	}
	if l := line("BUD-COMP", stone); !l.GetOutsideNaturalBudget() || !l.GetUncapped() {
		t.Errorf("BUD-COMP %+v", l)
	}
	if code, _ := doCall(t, s, "CalcRewardLedger", &pb.CalcRewardLedgerRequest{RealmId: "nope"}, &pb.CalcRewardLedgerResponse{}); code != 400 {
		t.Errorf("unknown realm: status %d, want 400", code)
	}
}
