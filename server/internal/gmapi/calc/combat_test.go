package calc

import (
	"math"
	"net/http"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// TC-DMG-001 and 试玩清单第 2 步: PVE 106 / 159, PVP 95 / 143, with every step.
func TestCalcDamageStandardSample(t *testing.T) {
	s := newTestServer(t)
	for _, c := range []struct {
		scene        string
		normal, crit int64
	}{{"PVE", 106, 159}, {"PVP", 95, 143}} {
		var resp pb.CalcDamageResponse
		mustOK(t)(doCall(t, s, "CalcDamage", standardDamage(c.scene), &resp))
		if resp.GetNormalDamage() != c.normal || resp.GetCritDamage() != c.crit {
			t.Fatalf("%s: normal %d crit %d, want %d %d", c.scene, resp.GetNormalDamage(), resp.GetCritDamage(), c.normal, c.crit)
		}
		if resp.GetRawDamage() != 170 {
			t.Fatalf("%s: raw %v, want 170", c.scene, resp.GetRawDamage())
		}
		if resp.GetNormalBlockedDamage() != c.normal || resp.GetCritBlockedDamage() != c.crit {
			t.Fatalf("%s: unblockable skill changed by block: %+v", c.scene, &resp)
		}
		steps := resp.GetSteps()
		if len(steps) < 9 || steps[0].GetStage() != "attack_sample" || steps[len(steps)-1].GetStage() != "block" {
			t.Fatalf("%s: steps %v", c.scene, steps)
		}
		last := steps[len(steps)-1]
		if math.Floor(last.GetNormalValue()) != float64(c.normal) || math.Floor(last.GetCritValue()) != float64(c.crit) {
			t.Fatalf("%s: last step %v", c.scene, last)
		}
		if resp.GetDefense().GetK() != 100 || resp.GetDefense().GetEffectiveDefense() != 60 {
			t.Fatalf("%s: defense %+v", c.scene, resp.GetDefense())
		}
		if resp.GetSeededRoll() == nil || resp.GetSeededRoll().GetFinalDamage() != c.normal {
			t.Fatalf("%s: seeded roll %+v (crit chance 0 → normal)", c.scene, resp.GetSeededRoll())
		}
		if math.Abs(resp.GetExpectedDamage()-last.GetNormalValue()) > 1e-9 {
			t.Fatalf("%s: expected %v, want the normal branch when crit chance is 0", c.scene, resp.GetExpectedDamage())
		}
	}
}

// TC-PEN-001 and 试玩清单第 3 步: effective defense 350.
func TestCalcDamageDefenseProcessing(t *testing.T) {
	s := newTestServer(t)
	req := standardDamage("PVE")
	req.Attacker.PercentPenBps, req.Attacker.FlatPen = 2500, 100
	req.Target.Defense, req.Target.PercentArmorBreakBps, req.Target.FlatArmorBreak = 800, 2000, 40
	var resp pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", req, &resp))
	if got := resp.GetDefense().GetEffectiveDefense(); got != 350 {
		t.Fatalf("effective defense %v, want 350", got)
	}
	if got := resp.GetDefense().GetAfterArmorBreak(); got != 600 {
		t.Fatalf("after armor break %v, want 600", got)
	}
}

// TC-CAP-001: 83% capped to 75%, minus resist 20% → 55%.
func TestCalcDamageCritCap(t *testing.T) {
	s := newTestServer(t)
	req := standardDamage("PVE")
	req.Attacker.CritChanceBps = 8300
	req.Target.CritResistBps = 2000
	var resp pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", req, &resp))
	c := resp.GetCrit()
	if c.GetSceneCapBps() != 7500 || c.GetCappedChanceBps() != 7500 || c.GetEffectiveChanceBps() != 5500 || c.GetEffectiveMult() != 1.5 {
		t.Fatalf("crit %+v", c)
	}
}

func TestCalcDamageBlockBranches(t *testing.T) {
	s := newTestServer(t)
	req := standardDamage("PVE")
	req.Skill.Blockable = true
	req.Target.BlockChanceBps, req.Target.BlockReductionBps = 5000, 3000
	var resp pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", req, &resp))
	if resp.GetNormalBlockedDamage() != 74 { // floor(106.25 × 0.7), combat TestBlock
		t.Fatalf("blocked %d, want 74", resp.GetNormalBlockedDamage())
	}
}

func TestCalcDamageInvalidInput(t *testing.T) {
	s := newTestServer(t)
	bad := []func(*pb.CalcDamageRequest){
		func(r *pb.CalcDamageRequest) { r.SceneType = "" },
		func(r *pb.CalcDamageRequest) { r.SceneType = "MOON" },
		func(r *pb.CalcDamageRequest) { r.Attacker = nil },
		func(r *pb.CalcDamageRequest) { r.Attacker.AttackMin = 200 },
		func(r *pb.CalcDamageRequest) { r.Attacker.AttackMin = -1 },
		func(r *pb.CalcDamageRequest) { r.Attacker.AttackSampleUMicro = i64(1000000) },
		func(r *pb.CalcDamageRequest) { r.Target.K = i64(0) },
		func(r *pb.CalcDamageRequest) { r.Target.K = nil }, // node anchors need realm data
	}
	for i, mut := range bad {
		req := standardDamage("PVE")
		mut(req)
		code, er := doCall(t, s, "CalcDamage", req, &pb.CalcDamageResponse{})
		if code == http.StatusOK || er.GetCode() == pb.ErrorCode_ERROR_CODE_INTERNAL {
			t.Errorf("case %d: status %d %v", i, code, er)
		}
	}
}

// TC-HEAL-001 and 试玩清单第 5 步: theoretical 166.32, missing 100 heals 100.
func TestCalcHealShieldHealSample(t *testing.T) {
	s := newTestServer(t)
	req := &pb.CalcHealShieldRequest{
		Ctx: &pb.CalcContext{}, SceneType: "PVP", AvgAttack: 100, TargetMaxHp: 100000,
		Heal: &pb.HealInput{CoefficientFp: 20000, FlatHeal: 100, HealBonusBps: 2000, HealReceivedBps: 1000, AntiHealBps: 4000, TargetMissingHp: 100},
	}
	var resp pb.CalcHealShieldResponse
	mustOK(t)(doCall(t, s, "CalcHealShield", req, &resp))
	h := resp.GetHeal()
	if math.Abs(h.GetTheoretical()-166.32) > 1e-9 || h.GetActual() != 100 || h.GetLimitedBy() != pb.HealLimit_HEAL_LIMIT_MISSING_HP {
		t.Fatalf("heal %+v", h)
	}
	req.Heal.TargetMissingHp = 1000
	mustOK(t)(doCall(t, s, "CalcHealShield", req, &resp))
	if resp.GetHeal().GetActual() != 166 || resp.GetHeal().GetLimitedBy() != pb.HealLimit_HEAL_LIMIT_NONE {
		t.Fatalf("full heal %+v", resp.GetHeal())
	}
}

// TC-REC-001 and 试玩清单第 5 步后半: PVP 20% then 15% → the second gives 10%.
func TestCalcHealShieldRecoveryBudget(t *testing.T) {
	s := newTestServer(t)
	req := &pb.CalcHealShieldRequest{
		Ctx: &pb.CalcContext{}, SceneType: "PVP", TargetMaxHp: 10000,
		RecoveryEvents: []*pb.RecoveryEvent{
			{OffsetMs: 0, Kind: pb.RecoveryKind_RECOVERY_KIND_HEAL, AmountMaxHpBps: 2000},
			{OffsetMs: 1000, Kind: pb.RecoveryKind_RECOVERY_KIND_HEAL, AmountMaxHpBps: 1500},
		},
	}
	var resp pb.CalcHealShieldResponse
	mustOK(t)(doCall(t, s, "CalcHealShield", req, &resp))
	r := resp.GetRecovery()
	if r.GetWindowMs() != 5000 || r.GetWindowCap() != 3000 || len(r.GetEvents()) != 2 {
		t.Fatalf("recovery %+v", r)
	}
	if e := r.GetEvents()[1]; e.GetRequested() != 1500 || e.GetApplied() != 1000 || e.GetWindowRemainingAfter() != 0 {
		t.Fatalf("second event %+v", e)
	}
}

// TC-SHIELD-001 needs existing shields of another kind: 35% present, a new
// 12% adds only 5%.
func TestCalcHealShieldShieldTotalCap(t *testing.T) {
	s := newTestServer(t)
	req := &pb.CalcHealShieldRequest{
		Ctx: &pb.CalcContext{}, SceneType: "PVE", TargetMaxHp: 10000,
		Shield: &pb.ShieldInput{MaxHpRatioBps: 1200, ExistingShieldTotal: 3500},
	}
	var resp pb.CalcHealShieldResponse
	mustOK(t)(doCall(t, s, "CalcHealShield", req, &resp))
	sh := resp.GetShield()
	if sh.GetGenerated() != 500 || sh.GetSingleCap() != 2500 || sh.GetTotalCapacityCap() != 4000 {
		t.Fatalf("shield %+v", sh)
	}
}

// TC-LS-001: HP loss 100, lifesteal 10%, PVP efficiency 0.5 → 5.
func TestCalcHealShieldLifesteal(t *testing.T) {
	s := newTestServer(t)
	req := &pb.CalcHealShieldRequest{
		Ctx: &pb.CalcContext{}, SceneType: "PVP", TargetMaxHp: 5000,
		Lifesteal: &pb.LifestealInput{ActualHpLoss: 100, LifestealBps: 1000},
	}
	var resp pb.CalcHealShieldResponse
	mustOK(t)(doCall(t, s, "CalcHealShield", req, &resp))
	if resp.GetLifesteal().GetActual() != 5 {
		t.Fatalf("lifesteal %+v", resp.GetLifesteal())
	}
}

// TC-CC-001 and 试玩清单第 6 步: 1.2 s, tenacity 20%, four times →
// 0.96, 0.48, 0.24 s, immune.
func TestCalcControlDurationSample(t *testing.T) {
	s := newTestServer(t)
	req := &pb.CalcControlDurationRequest{
		Ctx: &pb.CalcContext{}, DrGroup: "HARD", BaseDurationMs: 1200, TenacityBps: 2000,
		ApplyOffsetsMs: []int64{0, 1000, 2000, 3000},
	}
	var resp pb.CalcControlDurationResponse
	mustOK(t)(doCall(t, s, "CalcControlDuration", req, &resp))
	want := []int64{960, 480, 240, 0}
	if len(resp.GetApplications()) != 4 {
		t.Fatalf("applications %v", resp.GetApplications())
	}
	for i, a := range resp.GetApplications() {
		if a.GetDurationMs() != want[i] || a.GetImmune() != (i == 3) || a.GetDrStep() != int32(i) {
			t.Fatalf("application %d = %+v, want %d ms", i, a, want[i])
		}
	}
	if resp.GetApplications()[1].GetDrFactorBps() != 5000 || resp.GetEffectiveTenacityBps() != 2000 {
		t.Fatalf("dr factor / tenacity %+v", &resp)
	}
}

func TestCalcControlDurationResetAndBadGroup(t *testing.T) {
	s := newTestServer(t)
	req := &pb.CalcControlDurationRequest{
		Ctx: &pb.CalcContext{}, DrGroup: "HARD", BaseDurationMs: 1000,
		ApplyOffsetsMs: []int64{0, 20000},
	}
	var resp pb.CalcControlDurationResponse
	mustOK(t)(doCall(t, s, "CalcControlDuration", req, &resp))
	if a := resp.GetApplications()[1]; !a.GetDrResetBefore() || a.GetDurationMs() != 1000 {
		t.Fatalf("reset %+v", a)
	}
	req.DrGroup = "NOPE"
	if code, _ := doCall(t, s, "CalcControlDuration", req, &resp); code != http.StatusBadRequest {
		t.Fatalf("unknown group: status %d", code)
	}
	req.DrGroup, req.ApplyOffsetsMs = "HARD", []int64{1000, 0}
	if code, _ := doCall(t, s, "CalcControlDuration", req, &resp); code != http.StatusBadRequest {
		t.Fatalf("offsets out of order: status %d", code)
	}
}
