package formal

import (
	"slices"
	"strings"
	"testing"
)

// DEC-2026-085 (ISS-114): BUD-ACHIEVE caps are 0 spirit stone and 0
// material (02_requirements/00 §3.2), and a resource need draws on
// BUD-SOCIAL; BUD-COMP is outside the natural budget with no cap. No
// equipment cap is entered (the ledger report shows it as not set).
func TestDEC085AchieveAndComp(t *testing.T) {
	const set = "ECO-REWARD-LEDGER-V1"
	wantInts(t, set, map[string]int64{
		"budget.achieve.stone_cap_r":        0, // 默认0灵石
		"budget.achieve.material_cap_milli": 0, // 默认0
		"budget.comp.natural_budget":        0, // 不计自然预算但单列
	})
	if got := str(valueOf(t, set, "budget.achieve.resource_budget")); got != "social" {
		t.Errorf("budget.achieve.resource_budget %q, want social (确需资源时占用 BUD-SOCIAL)", got)
	}
	ps, _ := snap(t).ParamSet(set)
	for k := range ps.Params {
		if k == "budget.comp.stone_cap_r" || k == "budget.comp.material_cap_milli" || strings.HasSuffix(k, ".equipment_cap_milli") {
			t.Errorf("param:%s/%s must not be entered (no cap)", set, k)
		}
	}
}

// DEC-2026-085 (ISS-117): the four cooldown groups of 05 §10.4 that ignore
// cooldown reduction, named as the existing groups in upper snake case.
func TestDEC085CDRExemptGroups(t *testing.T) {
	got := strs(valueOf(t, "SKILL-SKILLS-V1", "cooldown.cdr_exempt_groups"))
	want := []string{"PUBLIC", "SAVE", "TRIGGER", "CONSUMABLE"} // 公共组CD、保命组CD、触发ICD、消耗品CD
	if !slices.Equal(got, want) {
		t.Errorf("cooldown.cdr_exempt_groups %v, want %v", got, want)
	}
}
