package bind

import "fmt"

// CritBaseMultiplier is the base crit damage multiplier, as basis points of
// damage (combat_rules.crit.damage_multiplier_ref; 02_requirements/05 §4.2).
// The workbench uses it when a request leaves the multiplier empty.
func CritBaseMultiplier(src Source) (int64, error) {
	rows := src.ActiveRows("combat/combat_rules")
	if len(rows) == 0 {
		return 0, &MissingTableError{Package: Combat, Table: "combat/combat_rules", Task: taskD08}
	}
	crit, _ := rows[0]["crit"].(map[string]any)
	ref, _ := crit["damage_multiplier_ref"].(string)
	if ref == "" {
		return 0, fmt.Errorf("combat/combat_rules: crit.damage_multiplier_ref missing")
	}
	return Resolver{Src: src}.Int(ref)
}
