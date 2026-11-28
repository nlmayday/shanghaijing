package check

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// DEC-2026-081: release change levels, layered status limits, and the
// schema refusing the old field names.

func issuesString(is []schema.Issue) string {
	var b strings.Builder
	for _, i := range is {
		b.WriteString(i.String() + "\n")
	}
	return b.String()
}

func releaseCtx(f *fixture) *Context {
	ctx := f.context()
	ctx.Release, ctx.IssuingValidation = true, true
	return ctx
}

func TestIdentityC3NeedsTwoApprovals(t *testing.T) {
	f := releaseFixture(t)
	f.release["change_levels"] = []any{"C1", "C3"}
	f.release["approval_ids"] = []any{"APR-1"}
	mustFail(t, checkIdentity(releaseCtx(f)), "CFG-CHK-013", "approval_ids", "C3")

	f.release["approval_ids"] = []any{"APR-1", "APR-2"}
	mustPass(t, checkIdentity(releaseCtx(f)))
}

func TestIdentityC4NeedsTwoApprovals(t *testing.T) {
	f := releaseFixture(t)
	f.release["change_levels"] = []any{"C4"}
	f.release["approval_ids"] = []any{"APR-1"}
	mustFail(t, checkIdentity(releaseCtx(f)), "CFG-CHK-013", "approval_ids", "C4")
}

func TestIdentityLowLevelOneApproval(t *testing.T) {
	f := releaseFixture(t)
	f.release["change_levels"] = []any{"C0", "C2"}
	f.release["approval_ids"] = []any{"APR-1"}
	mustPass(t, checkIdentity(releaseCtx(f)))
}

func TestIdentityChangeLevelsRequiredAndKnown(t *testing.T) {
	f := releaseFixture(t)
	delete(f.release, "change_levels")
	mustFail(t, checkIdentity(releaseCtx(f)), "CFG-CHK-013", "change_levels")

	f.release["change_levels"] = []any{"C9"}
	mustFail(t, checkIdentity(releaseCtx(f)), "CFG-CHK-013", "change_levels", "C9")
}

func layersFixture(t *testing.T) *fixture {
	f := newFixture(t).use("skill/status")
	f.setRows("skill/status", append(f.rows("skill/status"), map[string]any{
		"id": "sword_qi", "display_name_key": "loc.status.sword_qi.name", "status_id": "sword_qi",
		"category": "SCHOOL_RESOURCE", "stack_rule": "LAYERS", "dispel_level": "NONE",
		"end_rules": []any{"EXPIRE"}, "max_stacks": int64(3), "super_armor_immune": false,
		"death_map_change": map[string]any{"on_death": "REMOVE", "on_map_change": "REMOVE"}}))
	return f
}

func lastRow(f *fixture) map[string]any {
	rows := f.rows("skill/status")
	return rows[len(rows)-1]
}

func TestLayersStatusWithMaxStacksPasses(t *testing.T) {
	if fs := layersFixture(t).run(ExtraStatusStacks); len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
}

func TestLayersStatusMissingMaxStacksBlocks(t *testing.T) {
	f := layersFixture(t)
	delete(lastRow(f), "max_stacks")
	mustFail(t, f.run(ExtraStatusStacks), ExtraStatusStacks, "sword_qi", "max_stacks")
}

// DEC-2026-084 emptied the pending list: flaw now needs max_stacks like any
// other LAYERS status, so a missing value blocks.
func TestLayersStatusFlawNoLongerPending(t *testing.T) {
	f := layersFixture(t)
	last := lastRow(f)
	delete(last, "max_stacks")
	last["id"], last["status_id"] = "flaw", "flaw"
	fs := f.run(ExtraStatusStacks)
	if len(fs) != 1 || !fs[0].Blocking || !strings.Contains(fs[0].String(), "flaw") {
		t.Fatalf("want one blocking finding for flaw, got:\n%s", findingsText(fs))
	}
}

func TestMaxStacksOnlyForLayers(t *testing.T) {
	f := layersFixture(t)
	f.row("skill/status", 0)["max_stacks"] = int64(2) // example row 0 is not LAYERS
	_, issues := f.build()
	if !strings.Contains(issuesString(issues), "max_stacks") {
		t.Fatalf("max_stacks on a non-LAYERS status accepted:\n%s", issuesString(issues))
	}
}

func TestSchemaRejectsOldNames(t *testing.T) {
	cases := []struct {
		table, old string
		val        any
	}{
		{"skill/skills", "interrupt_by_damage_pct", int64(8)},
		{"loot/quality_pools", "source_type", "NORMAL_FIELD"},
		{"monster/monster_templates", "node_min", int64(1)},
		{"item/equipment_templates", "base_epu", []any{int64(1)}},
	}
	for _, c := range cases {
		f := newFixture(t).use(c.table)
		f.row(c.table, 0)[c.old] = c.val
		_, issues := f.build()
		if !strings.Contains(issuesString(issues), c.old) {
			t.Errorf("%s: field %s accepted:\n%s", c.table, c.old, issuesString(issues))
		}
	}
}

func TestSchemaControlDRMustBeList(t *testing.T) {
	f := newFixture(t).use("combat/combat_rules")
	row := f.row("combat/combat_rules", 0)
	if l, ok := row["control_dr"].([]any); ok {
		row["control_dr"] = l[0] // the single-object shape of before DEC-2026-081
	}
	_, issues := f.build()
	if !strings.Contains(issuesString(issues), "control_dr") {
		t.Fatalf("single-object control_dr accepted:\n%s", issuesString(issues))
	}
}

func TestSchemaRoundingMustBeStepList(t *testing.T) {
	f := newFixture(t).use("combat/combat_rules")
	f.row("combat/combat_rules", 0)["rounding"] = "FLOOR"
	_, issues := f.build()
	if !strings.Contains(issuesString(issues), "rounding") {
		t.Fatalf("scalar rounding accepted:\n%s", issuesString(issues))
	}
}
