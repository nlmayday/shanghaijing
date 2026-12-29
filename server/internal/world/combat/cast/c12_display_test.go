package cast_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

// P2-C12 (总指挥 2026-12-26): SkillDisplay carries the raw target rule, the
// second stage of a recast skill (window from configuration) and the
// conditions the caster's mechanics require (display only).

func TestDisplayTargetRuleRaw(t *testing.T) {
	bk := book(t)
	for id, want := range map[string]pb.SkillTargetRule{
		"bcd_a0": pb.SkillTargetRule_SKILL_TARGET_RULE_ENEMY,
		"qmj_a1": pb.SkillTargetRule_SKILL_TARGET_RULE_DIRECTION,
		"bcd_a2": pb.SkillTargetRule_SKILL_TARGET_RULE_ALLY_OR_SELF,
		"zyw_j2": pb.SkillTargetRule_SKILL_TARGET_RULE_ALLY,
		"wly_f2": pb.SkillTargetRule_SKILL_TARGET_RULE_SELF,
	} {
		en, ok := bk.Entry(build.SkillID(id))
		if !ok {
			t.Fatalf("no entry %s", id)
		}
		if got := en.Display.GetTargetRule(); got != want {
			t.Errorf("%s target_rule %v, want %v", id, got, want)
		}
		if got := pb.SkillTargetRule_value["SKILL_TARGET_RULE_"+en.Contract.TargetRule]; got != int32(en.Display.GetTargetRule()) {
			t.Errorf("%s target_rule %v is not config %q", id, en.Display.GetTargetRule(), en.Contract.TargetRule)
		}
	}
}

// 乘风返影 is recast as itself within the return point's window, whose
// length is that effects row's duration_ms; single-stage skills carry none.
func TestDisplayRecastFromConfig(t *testing.T) {
	bk := book(t)
	en, _ := bk.Entry("wly_f2")
	var window uint32
	for _, id := range en.Effects {
		if d, ok := bk.Effect(id); ok && d.Handler == "return_point" {
			window = uint32(d.Duration)
		}
	}
	if window == 0 {
		t.Fatal("wly_f2 has no return_point effect with a duration")
	}
	rc := en.Display.GetRecast()
	if rc == nil || rc.GetWindowMs() != window || rc.GetStage2SkillId() != "wly_f2" ||
		rc.GetStage2TargetRule() != pb.SkillTargetRule_SKILL_TARGET_RULE_SELF ||
		rc.GetStage2AimKind() != pb.SkillAimKind_SKILL_AIM_KIND_SELF || rc.GetStage2RangeMm() != en.Display.GetRangeMm() {
		t.Fatalf("wly_f2 recast %v, want window %d same skill", rc, window)
	}
	if q, _ := bk.Entry("qmj_a1"); q.Display.GetRecast() != nil {
		t.Errorf("qmj_a1 recast %v, want none", q.Display.GetRecast())
	}
}

// 破军斩 (qmj_s2) needs one flaw on the target under 青冥剑诀·杀: the
// condition rides the caster's own display; the book's shared one stays
// bare.
func TestDisplayConditionsFromMechanics(t *testing.T) {
	bk := book(t)
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 5, "qmj_a1", "qmj_s2")
	d := displayOf(m.Displays(w, c), "qmj_s2")
	if d == nil {
		t.Fatal("qmj_s2 not displayed")
	}
	cs := d.GetConditions()
	if len(cs) != 1 || cs[0].GetHolder() != pb.SkillConditionHolder_SKILL_CONDITION_HOLDER_TARGET ||
		cs[0].GetStatusId() != "flaw" || cs[0].GetMinStacks() != 1 ||
		cs[0].GetCategory() != pb.StatusCategory_STATUS_CATEGORY_SCHOOL_RESOURCE {
		t.Fatalf("qmj_s2 conditions %v, want [{TARGET flaw 1 SCHOOL_RESOURCE}]", cs)
	}
	if a := displayOf(m.Displays(w, c), "qmj_a1"); len(a.GetConditions()) != 0 {
		t.Errorf("qmj_a1 conditions %v, want none", a.GetConditions())
	}
	if en, _ := bk.Entry("qmj_s2"); len(en.Display.GetConditions()) != 0 {
		t.Errorf("shared display written: %v", en.Display.GetConditions())
	}
}

// 万灵同契 (wly_q2) needs one 兽印 on the target (总指挥裁定 ISS-374): the
// condition comes from its repeated-strike row (handler
// repeat_strikes_on_status, status_id) and rides the caster's own display,
// so the key greys out on an unmarked target. No other wly skill gets one
// (P2-F04 follow-up).
func TestDisplayConditionsFromStrikeRow(t *testing.T) {
	bk := book(t)
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 9, "wly_a1", "wly_q1", "wly_q2")
	c.Skills.Class, c.Skills.Manual, c.Skills.Basic = "wly", "wly_qi", "wly_a0"
	row, ok := bk.Effect("wly_q2_strikes")
	if !ok || row.Status == "" {
		t.Fatal("wly_q2_strikes has no status_id")
	}
	ds := m.Displays(w, c)
	if displayOf(ds, "wly_q2") == nil {
		t.Fatal("wly_q2 not displayed")
	}
	for _, d := range ds {
		cs := d.GetConditions()
		if d.GetSkillId() != "wly_q2" {
			if len(cs) != 0 {
				t.Errorf("%s conditions %v, want none", d.GetSkillId(), cs)
			}
			continue
		}
		if len(cs) != 1 || cs[0].GetHolder() != pb.SkillConditionHolder_SKILL_CONDITION_HOLDER_TARGET ||
			cs[0].GetStatusId() != row.Status || cs[0].GetMinStacks() != 1 ||
			cs[0].GetCategory() != pb.StatusCategory_STATUS_CATEGORY_MARK {
			t.Fatalf("wly_q2 conditions %v, want [{TARGET %s 1 MARK}]", cs, row.Status)
		}
	}
	if en, _ := bk.Entry("wly_q2"); len(en.Display.GetConditions()) != 0 {
		t.Errorf("shared display written: %v", en.Display.GetConditions())
	}
}
