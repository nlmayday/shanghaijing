//go:build shjrange

package main

import (
	"context"
	"strconv"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

func statID(s string) attr.StatID { return attr.StatID(s) }
func itoa(v int64) string         { return strconv.FormatInt(v, 10) }

// F04 constants the checks compare with: the configuration's values
// (skills wly_q2 windup_ms, effects wly_q2_strikes interval per ISS-374
// 总指挥暂定 300 ms, wly_f1_field tick_interval_ms), named here only to
// report against; the tolerance is one world tick plus scheduling slack.
const (
	f04Windup    = 650
	f04Interval  = 300
	f04FieldTick = 1000
	f04SlackMs   = 120
)

// waitFree pumps until the character's own cast has recovered.
func (b *rbot) waitFree() {
	for i := 0; i < 100 && (now() < b.lockedUntil || b.stunned); i++ {
		b.pump(50 * time.Millisecond)
	}
	b.pump(100 * time.Millisecond)
}

// sinceLog returns the events logged from index i.
func (b *rbot) sinceLog(i int) []tickEvent { return b.log[i:] }

// TestRangeRecheckF04Wanling: a wly character at node 8 (筑基顶, the node
// the F04 coefficient check used; wly_q2 opens at node 5) with the qi
// manual and its G1 bar, on the range dummy.
func TestRangeRecheckF04Wanling(t *testing.T) {
	needRecheck(t)
	env := rangeEnv(t)
	g := g1Of(t, env, "wly", 8)
	openClass(t, env, "wly")
	env[envRangeClass], env[envRangeNode], env[envRangeManual], env[envRangeBar] = "wly", "8", string(g.Manual), barEnv(g.Bar)
	r, game := startRangeProcT(t, env)
	b := enterBot(t, game)
	t.Logf("entered: node %d manual %s equipped %v", b.snap.GetSelf().GetRealmNode(), b.snap.GetSelf().GetManualId(),
		b.snap.GetSelf().GetEquippedSkillIds())
	dummy := dummyOf(b)

	// SkillDisplay condition.
	if d := skillDisplay(b, "wly_q2"); d == nil {
		t.Error("FAIL display: wly_q2 not in SelfState.skills")
	} else {
		cs := d.GetConditions()
		ok := len(cs) == 1 && cs[0].GetHolder() == pb.SkillConditionHolder_SKILL_CONDITION_HOLDER_TARGET &&
			cs[0].GetStatusId() == "mark" && cs[0].GetMinStacks() == 1
		t.Logf("%s display: wly_q2 conditions %v", passFail(ok), cs)
		if !ok {
			t.Fail()
		}
	}

	// Unmarked: refused 1024, no MP, no cooldown.
	b.waitFree()
	mp0, i0 := b.mp, len(b.log)
	b.cast("wly_q2", dummy, nil)
	b.pump(1200 * time.Millisecond)
	var code pb.ErrorCode
	for _, e := range b.errs {
		if e.skill == "wly_q2" {
			code = e.code
		}
	}
	cd, cast := false, false
	for _, te := range b.sinceLog(i0) {
		for _, c := range te.ev.GetCooldownSync().GetCooldowns() {
			cd = cd || c.GetSkillId() == "wly_q2"
		}
		cast = cast || te.ev.GetCastStarted().GetSkillId() == "wly_q2"
	}
	ok := code == pb.ErrorCode_ERROR_CODE_SKILL_TARGET_NOT_MARKED && !cd && !cast && b.mp >= mp0
	t.Logf("%s unmarked: error %s (%d), MP %d→%d, wly_q2 cooldown sync %v, cast started %v", passFail(ok), code, int32(code), mp0, b.mp, cd, cast)
	if !ok {
		t.Fail()
	}

	// Marked: three strikes, 650 then 300 ms apart, each its own settlement.
	w, by := gmOf(r, b.char)
	crits, mixed := strikeRounds(t, b, w, by, dummy, 8, "")
	t.Logf("strike crits over 8 casts: %d of 24; casts with mixed crit/non-crit strikes: %d", crits, mixed)
	// The bare node-8 panel rarely crits: a GM crit chance source (a tool
	// setting on the test character) shows each strike rolls on its own.
	if _, err := w.SetAttributes(context.Background(), by, &pb.SetAttributesRequest{
		Target:    &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: b.char}},
		Overrides: []*pb.StatEntry{{StatId: "CRIT_CHANCE", Value: 5000}}}); err != nil {
		t.Fatal(err)
	}
	crits, mixed = strikeRounds(t, b, w, by, dummy, 8, "crit+5000 ")
	ok = mixed > 0
	t.Logf("%s own crit rolls: with GM CRIT_CHANCE +5000 bps, %d of 24 strikes crit, %d of 8 casts mixed crit and non-crit strikes",
		passFail(ok), crits, mixed)
	if !ok {
		t.Fail()
	}
}

// strikeRounds marks the dummy and casts 万灵同契 n times (cooldowns
// cleared by GM between rounds), checking each cast's strikes; it returns
// the crit count and the casts whose strikes mixed crits and non-crits.
func strikeRounds(t *testing.T, b *rbot, w *world.Service, by port.GMCaller, dummy uint64, n int, label string) (int, int) {
	t.Helper()
	crits, mixed := 0, 0
	for round := 1; round <= n; round++ {
		if _, err := w.ClearCooldowns(context.Background(), by, &pb.ClearCooldownsRequest{
			Target: &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: b.char}}}); err != nil {
			t.Fatal(err)
		}
		need := skillDisplay(b, "wly_q1").GetCost() + skillDisplay(b, "wly_q2").GetCost()
		for i := 0; i < 600 && b.mp < need; i++ { // MP regenerates between rounds
			b.pump(100 * time.Millisecond)
		}
		b.waitFree()
		b.cast("wly_q1", dummy, nil)
		b.pump(100 * time.Millisecond)
		b.waitFree()
		i1 := len(b.log)
		b.cast("wly_q2", dummy, nil)
		b.pump(2500 * time.Millisecond)
		var start int64
		var hits []tickEvent
		for _, te := range b.sinceLog(i1) {
			if c := te.ev.GetCastStarted(); c.GetSkillId() == "wly_q2" && c.GetCasterEntityId() == b.me {
				start = te.at
			}
			if d := te.ev.GetDamageDealt(); d.GetSkillId() == "wly_q2" && d.GetTargetEntityId() == dummy {
				hits = append(hits, te)
			}
		}
		rel, ids, nc := []int64{}, map[uint64]bool{}, 0
		for _, h := range hits {
			rel = append(rel, h.at-start)
			ids[h.ev.GetDamageDealt().GetEventId()] = true
			if h.ev.GetDamageDealt().GetCritical() {
				nc++
			}
		}
		crits += nc
		if nc > 0 && nc < len(hits) {
			mixed++
		}
		ok := start > 0 && len(hits) == 3 && len(ids) == 3 && timesOK(rel)
		dmg := []int64{}
		for _, h := range hits {
			dmg = append(dmg, h.ev.GetDamageDealt().GetHpDamage())
		}
		t.Logf("%s %smarked round %d: %d strikes at +%v ms after CastStarted, damage %v, crits %d, distinct event IDs %d; MP %d",
			passFail(ok), label, round, len(hits), rel, dmg, nc, len(ids), b.mp)
		if !ok {
			t.Fail()
		}
	}
	return crits, mixed
}

// timesOK: strikes at the windup's end, then one interval apart.
func timesOK(rel []int64) bool {
	if len(rel) != 3 {
		return false
	}
	want := []int64{f04Windup, f04Windup + f04Interval, f04Windup + 2*f04Interval}
	for i := range rel {
		if d := rel[i] - want[i]; d < -f04SlackMs || d > f04SlackMs {
			return false
		}
	}
	return true
}

func passFail(ok bool) string {
	if ok {
		return "PASS"
	}
	return "FAIL"
}

// TestRangeRecheckF04Field: 风缚场 wly_f1 (feng manual) on the dummy: the
// first damage tick one tick interval after the commit, none at it.
func TestRangeRecheckF04Field(t *testing.T) {
	needRecheck(t)
	env := rangeEnv(t)
	openClass(t, env, "wly")
	env[envRangeClass], env[envRangeNode], env[envRangeManual], env[envRangeBar] = "wly", "8", "wly_feng", "wly_f1"
	_, game := startRangeProcT(t, env)
	b := enterBot(t, game)
	dummy := dummyOf(b)
	at := b.ents[dummy]
	for round := 1; round <= 2; round++ {
		b.waitFree()
		for now() < b.readyAt["wly_f1"] {
			b.pump(100 * time.Millisecond)
		}
		i0 := len(b.log)
		b.cast("wly_f1", 0, &at)
		b.pump(5500 * time.Millisecond)
		var commit, castTick int64
		var ticks []int64
		for _, te := range b.sinceLog(i0) {
			if c := te.ev.GetCastStarted(); c.GetSkillId() == "wly_f1" && c.GetCasterEntityId() == b.me {
				commit, castTick = c.GetCommitAtUnixMs(), te.at
			}
			if d := te.ev.GetDamageDealt(); d.GetSkillId() == "wly_f1" && d.GetTargetEntityId() == dummy {
				ticks = append(ticks, te.at-commit)
			}
		}
		ok := commit > 0 && len(ticks) > 0 && ticks[0] >= f04FieldTick-f04SlackMs && ticks[0] <= f04FieldTick+f04SlackMs
		t.Logf("%s field round %d: cast tick +%d ms to commit; damage ticks at +%v ms after the commit (errors %v)",
			passFail(ok), round, commit-castTick, ticks, b.errs)
		if !ok {
			t.Fail()
		}
		if round == 1 {
			r := waitCooldownNote(b)
			t.Logf("wly_f1 ready again in %d ms", r)
		}
	}
}

func waitCooldownNote(b *rbot) int64 { return max(b.readyAt["wly_f1"]-now(), 0) }
