// Package itemuse reads the use rules of the consumables the map loop
// applies (P2-A16; 02_requirements/24 §3.1): for each recovery potion
// template its effects row, its shared cooldown group and length and its
// realm tier, all from item/item_templates. Templates without a rule here
// (the recall talisman, the help flare) are not used through the loop yet.
package itemuse

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

const table = "item/item_templates"

// useKinds are the use_kind values whose effect the loop applies.
var useKinds = map[string]bool{"RECOVER_HP": true, "RECOVER_MP": true}

// Rule is one template's use rule.
type Rule struct {
	Effect   string     // use_effect_id (skill/effects)
	Group    string     // cooldown_group: templates of one group share it
	Cooldown num.Millis // cooldown_ms_ref
	Tier     int        // realm_tier (realm_order of the item's realm)
}

// Rules are the use rules by template ID.
type Rules struct{ by map[string]Rule }

// Bind reads the rules of the recovery potions.
func Bind(src bind.Source) (Rules, error) {
	res := bind.Resolver{Src: src}
	out := Rules{by: map[string]Rule{}}
	for _, r := range src.ActiveRows(table) {
		id, _ := r["template_id"].(string)
		kind, _ := r["use_kind"].(string)
		if id == "" || !useKinds[kind] {
			continue
		}
		ref, _ := r["cooldown_ms_ref"].(string)
		cd, err := res.Int(ref)
		if err != nil {
			return Rules{}, fmt.Errorf("itemuse: %s cooldown: %w", id, err)
		}
		eff, _ := r["use_effect_id"].(string)
		grp, _ := r["cooldown_group"].(string)
		tier, _ := r["realm_tier"].(int64)
		if eff == "" || grp == "" || cd <= 0 || tier < 1 {
			return Rules{}, fmt.Errorf("itemuse: %s needs use_effect_id, cooldown_group, a positive cooldown and realm_tier", id)
		}
		out.by[id] = Rule{Effect: eff, Group: grp, Cooldown: num.Millis(cd), Tier: int(tier)}
	}
	return out, nil
}

// Use is template's rule; false when the loop does not apply its use.
func (r Rules) Use(template string) (Rule, bool) {
	u, ok := r.by[template]
	return u, ok
}
