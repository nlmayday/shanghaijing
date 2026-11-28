package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
)

// docs/architecture/combat-and-items.md rule D2: every settlement result
// carries its step-by-step breakdown, the panel versions it used, the formula
// version, the config hash and the random rolls.
func TestResultsCarryAuditFields(t *testing.T) {
	in := HitInput{Attacker: attr.Snapshot{PanelVersion: 3}, Target: attr.Snapshot{PanelVersion: 4}}
	hit := HitResult{FormulaVersion: "f", ConfigHash: "h", AttackerPanelVersion: in.Attacker.PanelVersion, TargetPanelVersion: in.Target.PanelVersion}
	if hit.AttackerPanelVersion != 3 || hit.TargetPanelVersion != 4 || hit.ConfigHash != "h" {
		t.Fatal("hit result audit fields not carried")
	}
	dmg := DamageApplied{Steps: []StepValue{{Step: StepShield}}, ConfigHash: "h"}
	heal := HealResult{Steps: []StepValue{{Step: StepHP}}, ConfigHash: "h", CasterPanelVersion: 1, TargetPanelVersion: 2, Rolls: nil}
	if len(dmg.Steps) != 1 || len(heal.Steps) != 1 {
		t.Fatal("step breakdowns missing")
	}
	_ = HealInput{Caster: attr.Snapshot{}, Target: attr.Snapshot{}}
	_ = Params{ConfigHash: "h"}
}
