package loadout_test

import (
	"slices"
	"testing"
)

// ISS-351 (总指挥临时口径 2026-12-26): a manual switch keeps the skills
// still legal under the new manual and removes only the violators, listed
// in AssetCommandResult.loadout_removed_skill_ids in slot order. A
// character that never saved a bar starts from the default bar the world
// filled on entering (rules/skill.DefaultBar), not from an empty one.

func TestSwitchNeverSavedKeepsDefaultBar(t *testing.T) {
	v := newEnv(t, 0)
	v.atNode(t, 4)
	r := v.switchTo(t, "s1", "qmj_qing")
	wantResult(t, "trial switch", r, 0)
	wantBar(t, "default bar kept", v.saved(t), "qmj_a1", "qmj_a2", "qmj_a3")
	if got := r.GetLoadoutRemovedSkillIds(); len(got) != 0 {
		t.Fatalf("removed %v, want none", got)
	}
}

func TestSwitchRemovesOnlyViolators(t *testing.T) {
	v := newEnv(t, 0)
	v.atNode(t, 5)
	wantResult(t, "sha bar with its finisher", v.setBar(t, "b1", "qmj_a1", "qmj_s2", "qmj_a3"), 0)
	r := v.switchTo(t, "s1", "qmj_qing")
	wantResult(t, "trial switch", r, 0)
	wantBar(t, "finisher removed, the rest kept", v.saved(t), "qmj_a1", "", "qmj_a3")
	want := []string{"qmj_s2"}
	if got := r.GetLoadoutRemovedSkillIds(); !slices.Equal(got, want) {
		t.Fatalf("removed %v, want %v", got, want)
	}
	again := v.switchTo(t, "s1", "qmj_qing")
	if got := again.GetLoadoutRemovedSkillIds(); !slices.Equal(got, want) || again.GetCommittedAtUnixMs() != r.GetCommittedAtUnixMs() {
		t.Fatalf("replay removed %v at %d, want %v at %d", got, again.GetCommittedAtUnixMs(), want, r.GetCommittedAtUnixMs())
	}
}

// A refused switch carries no removed list.
func TestSwitchRefusedRemovesNothing(t *testing.T) {
	v := newEnv(t, 0)
	v.atNode(t, 5)
	wantResult(t, "sha bar with its finisher", v.setBar(t, "b1", "qmj_a1", "qmj_s2"), 0)
	r := v.switchTo(t, "s1", "qmj_sha")
	wantResult(t, "switch to the current manual", r, codeArg)
	if got := r.GetLoadoutRemovedSkillIds(); len(got) != 0 {
		t.Fatalf("refusal removed %v", got)
	}
}
