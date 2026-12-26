package loadout_test

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

const (
	codeInvalid   = pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID
	codeLocked    = pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED
	codeCooldown  = pb.ErrorCode_ERROR_CODE_REALM_MANUAL_SWITCH_COOLDOWN
	codeNoTrial   = pb.ErrorCode_ERROR_CODE_REALM_MANUAL_LOCKED
	codeNoStone   = pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT
	codeArg       = pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	codeUnknown   = pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN
	switchCooling = 30 * time.Minute // SKILL-MANUALS-V1 switch_rule.cooldown_ms
)

// A character with no row has its class's first manual, no saved bar and
// no switch used (the world fills the bar on entering, as before).
func TestReadDefaults(t *testing.T) {
	v := newEnv(t, 0)
	s := v.saved(t)
	if s.Found || s.Manual != "qmj_sha" || len(s.Bar) != 0 || s.Switch.TrialUsed || !s.Switch.CooldownUntil.IsZero() {
		t.Fatalf("defaults %+v", s)
	}
}

// 04 §2.2: three class slots unlocking at nodes 1–3; at most two skills
// of the current manual; at most one shallow skill of the other manual;
// finishers only with their own manual. The bar is stored in slot order
// with empty slots, a refused bar changes nothing.
func TestSkillLoadoutSetRules(t *testing.T) {
	v := newEnv(t, 0)
	wantResult(t, "first slot at node 1", v.setBar(t, "b1", "qmj_a1", "", ""), 0)
	wantBar(t, "node 1", v.saved(t), "qmj_a1")
	wantResult(t, "second slot locked at node 1", v.setBar(t, "b2", "qmj_a1", "qmj_a2"), codeLocked)
	wantResult(t, "skill in a locked slot", v.setBar(t, "b3", "", "qmj_a1"), codeInvalid)
	wantResult(t, "basic attack in a slot", v.setBar(t, "b4", "qmj_a0"), codeInvalid)
	wantResult(t, "another class's skill", v.setBar(t, "b5", "zyw_a1"), codeUnknown)
	wantResult(t, "unknown skill", v.setBar(t, "b6", "nope"), codeUnknown)
	v.atNode(t, 3)
	wantResult(t, "three core skills at node 3", v.setBar(t, "b7", "qmj_a1", "qmj_a2", "qmj_a3"), 0)
	wantResult(t, "four slots", v.setBar(t, "b8", "qmj_a1", "qmj_a2", "qmj_a3", "qmj_s1"), codeInvalid)
	wantResult(t, "finisher before node 5", v.setBar(t, "b9", "qmj_s2"), codeLocked)
	wantResult(t, "shallow skills of both manuals", v.setBar(t, "b10", "qmj_s1", "", "qmj_q1"), 0)
	wantBar(t, "gap kept", v.saved(t), "qmj_s1", "", "qmj_q1")
	v.atNode(t, 5)
	wantResult(t, "two current-manual skills and the other's shallow", v.setBar(t, "b11", "qmj_s1", "qmj_s2", "qmj_q1"), 0)
	wantResult(t, "other manual's finisher", v.setBar(t, "b12", "qmj_a1", "qmj_q2"), codeInvalid)
	wantResult(t, "two other-manual skills", v.setBar(t, "b13", "qmj_q1", "qmj_q2", "qmj_a1"), codeInvalid)
	wantResult(t, "duplicate", v.setBar(t, "b14", "qmj_a1", "qmj_a1"), codeInvalid)
	wantBar(t, "refusals change nothing", v.saved(t), "qmj_s1", "qmj_s2", "qmj_q1")
	if r := v.setBar(t, "b11", "qmj_s1", "qmj_s2", "qmj_q1"); r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("resend of b11: %v", r.GetResult())
	}
	if n := v.int(t, `SELECT version FROM character_skill_loadouts WHERE character_id = $1`, char); n != 4 {
		t.Errorf("version %d after four committed sets", n)
	}
}

// 06 §11: the manual trial unlocks with the shallow skills (node 3); the
// first trial is free; every switch starts the cooldown (an absolute end)
// and a switch inside it is refused; afterwards a switch costs the
// configured fee of the realm; the first switch after a major breakthrough
// is free again. The bar keeps what the new manual allows.
func TestManualSwitchFees(t *testing.T) {
	v := newEnv(t, 1000)
	v.atNode(t, 2)
	wantResult(t, "before the trial node", v.switchTo(t, "m0", "qmj_qing"), codeNoTrial)
	v.atNode(t, 5)
	wantResult(t, "bar before the switch", v.setBar(t, "b1", "qmj_s1", "qmj_s2", "qmj_a1"), 0)
	v.atNode(t, 3)

	r := v.switchTo(t, "m1", "qmj_qing")
	wantResult(t, "first trial", r, 0)
	s := v.saved(t)
	if s.Manual != "qmj_qing" || !s.Switch.TrialUsed || !s.Switch.CooldownUntil.Equal(t0.Add(switchCooling)) ||
		v.balance(t) != 1000 || len(r.GetCosts()) != 0 {
		t.Fatalf("first trial: %+v balance %d costs %v", s, v.balance(t), r.GetCosts())
	}
	wantBar(t, "the old finisher leaves, the old shallow stays", s, "qmj_s1", "", "qmj_a1")

	v.clk.Advance(switchCooling - time.Second)
	wantResult(t, "inside the cooldown", v.switchTo(t, "m2", "qmj_sha"), codeCooldown)
	if v.saved(t).Manual != "qmj_qing" || v.balance(t) != 1000 {
		t.Fatal("a refused switch changed something")
	}

	v.clk.Advance(time.Second)
	r = v.switchTo(t, "m3", "qmj_sha")
	wantResult(t, "paid lianqi switch", r, 0)
	if v.balance(t) != 850 || len(r.GetCosts()) != 1 || r.GetCosts()[0].GetAmount() != 150 {
		t.Fatalf("lianqi fee: balance %d costs %v", v.balance(t), r.GetCosts())
	}
	// P2-C12b: the fee's ledger row is the result's wallet entry.
	if es := r.GetViews().GetWalletEntries(); len(es) != 1 || es[0].GetAmount() != 150 ||
		es[0].GetReason() != pb.WalletEntryReason_WALLET_ENTRY_REASON_MANUAL_SWITCH_FEE {
		t.Fatalf("wallet_entries %v, want the 150 switch fee", es)
	}
	if n := v.int(t, `SELECT count(*) FROM wallet_entries WHERE request_id = 'm3' AND source_class = 'SINK'
		AND sink_subclass = 'MANUAL_SWITCH' AND direction = 'DEBIT' AND amount = 150`); n != 1 {
		t.Fatalf("%d fee entries", n)
	}

	v.atNode(t, 5) // broke through to zhuji
	v.clk.Advance(switchCooling)
	wantResult(t, "first switch after the breakthrough", v.switchTo(t, "m4", "qmj_qing"), 0)
	if v.balance(t) != 850 {
		t.Fatalf("post-breakthrough switch charged: %d", v.balance(t))
	}
	v.clk.Advance(switchCooling)
	wantResult(t, "paid zhuji switch", v.switchTo(t, "m5", "qmj_sha"), 0)
	if v.balance(t) != 850-213 {
		t.Fatalf("zhuji fee: balance %d", v.balance(t))
	}
	if len(v.events.refused) != 0 {
		t.Errorf("registry refused events: %v", v.events.refused)
	}
}

// The switch is one asset command: a resend of the same request_id
// returns the original result and charges once; a short balance is
// refused; a failed commit rolls back the fee, the manual, the cooldown
// and the free switch together.
func TestManualSwitchAssetCommand(t *testing.T) {
	v := newEnv(t, 200)
	v.atNode(t, 3)
	wantResult(t, "trial", v.switchTo(t, "m1", "qmj_qing"), 0)
	v.clk.Advance(switchCooling)
	first := v.switchTo(t, "m2", "qmj_sha")
	wantResult(t, "paid", first, 0)
	v.clk.Advance(switchCooling)
	again := v.switchTo(t, "m2", "qmj_sha")
	if again.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || again.GetCommittedAtUnixMs() != first.GetCommittedAtUnixMs() ||
		v.balance(t) != 50 {
		t.Fatalf("resend: %v committed %d/%d balance %d", again.GetResult(), again.GetCommittedAtUnixMs(),
			first.GetCommittedAtUnixMs(), v.balance(t))
	}
	before := v.saved(t)
	wantResult(t, "short balance", v.switchTo(t, "m3", "qmj_qing"), codeNoStone)
	if got := v.saved(t); got.Manual != "qmj_sha" || got.Version != before.Version || v.balance(t) != 50 {
		t.Fatalf("short balance changed %+v balance %d", got, v.balance(t))
	}
	v.fund(t, 1000)
	v.failAt = true
	if r := v.switchTo(t, "m4", "qmj_qing"); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("switch through a failed commit")
	}
	got := v.saved(t)
	if got.Manual != "qmj_sha" || got.Version != before.Version || !got.Switch.CooldownUntil.Equal(before.Switch.CooldownUntil) ||
		got.Switch.FreeUsedRealm != before.Switch.FreeUsedRealm || v.balance(t) != 1050 {
		t.Fatalf("rolled-back switch left %+v balance %d", got, v.balance(t))
	}
	if n := v.int(t, `SELECT count(*) FROM wallet_entries WHERE request_id = 'm4'`); n != 0 {
		t.Fatalf("rolled-back switch left %d entries", n)
	}
	v.failAt = false
	wantResult(t, "same manual", v.switchTo(t, "m5", "qmj_sha"), codeArg)
	wantResult(t, "another class's manual", v.switchTo(t, "m6", "zyw_jin"), codeArg)
	wantResult(t, "unknown manual", v.switchTo(t, "m7", "nope"), codeArg)
	if v.saved(t).Manual != "qmj_sha" {
		t.Fatal("refusals changed the manual")
	}
}
