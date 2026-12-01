package cast

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// CheckRegistry reports configuration that names a behaviour or handler
// key the registry does not hold (P1-A17): every non-empty
// skills.behavior_id and effects.handler_id must be registered. The error
// lists each missing key once with the rows naming it, sorted.
func CheckRegistry(src bind.Source, reg *api.Registry) error {
	return check(src, reg, nil, nil)
}

// CheckRegistryCreatable is CheckRegistry limited to what this phase can
// reach (P1-A17 follow-up ⑤): the skills of classes with
// classes.creatable_this_phase and the monster skills, the effects those
// skills apply, and the node effects of the creatable classes' manuals.
// Keys of closed classes (and soul abilities) are not reported until the
// class opens.
//
// Not wired into start-up or data-check yet: F02 wires it once it
// registers the swordsman's keys.
func CheckRegistryCreatable(src bind.Source, reg *api.Registry) error {
	open := map[string]bool{}
	for _, r := range src.ActiveRows("class/classes") {
		if v, _ := r["creatable_this_phase"].(bool); v {
			open[str(r["class_id"])] = true
		}
	}
	skills, effects := map[string]bool{}, map[string]bool{}
	for _, r := range src.ActiveRows("skill/skills") {
		if !open[str(r["class_owner"])] && str(r["monster_owner"]) == "" {
			continue
		}
		skills[str(r["id"])] = true
		for _, e := range appliedEffects(r) {
			effects[e] = true
		}
	}
	for _, m := range src.ActiveRows("skill/manuals") {
		if !open[str(m["class_id"])] {
			continue
		}
		nodes, _ := m["passive_nodes"].([]any)
		for _, n := range nodes {
			nm, _ := n.(map[string]any)
			ids, _ := nm["effect_ids"].([]any)
			for _, v := range ids {
				effects[str(v)] = true
			}
		}
	}
	return check(src, reg, skills, effects)
}

// check reports the unregistered keys of the skills and effects rows in
// scope (nil: every row).
func check(src bind.Source, reg *api.Registry, skills, effects map[string]bool) error {
	if reg == nil {
		reg = api.NewRegistry()
	}
	var errs []error
	for _, r := range src.ActiveRows("skill/skills") {
		if k := str(r["behavior_id"]); k != "" && (skills == nil || skills[str(r["id"])]) {
			b, ok := reg.Skill(api.BehaviorID(k))
			if !ok {
				errs = append(errs, fmt.Errorf("skills %s: behavior_id %q is not registered", str(r["id"]), k))
				continue
			}
			if d, ok := b.(api.Displacing); ok && d.DisplacesThroughContext() && str(r["movement_rule"]) != "" {
				errs = append(errs, fmt.Errorf("skills %s: behaviour %q displaces through Context but movement_rule %s is the kernel's (DEC-2026-141)",
					str(r["id"]), k, str(r["movement_rule"])))
			}
		}
	}
	for _, r := range src.ActiveRows("skill/effects") {
		if k := str(r["handler_id"]); k != "" && (effects == nil || effects[str(r["id"])]) {
			if _, ok := reg.Effect(api.HandlerID(k)); !ok {
				errs = append(errs, fmt.Errorf("effects %s: handler_id %q is not registered", str(r["id"]), k))
			}
		}
	}
	return joined(errs)
}

func joined(errs []error) error {
	slices.SortFunc(errs, func(a, b error) int {
		switch {
		case a.Error() < b.Error():
			return -1
		case a.Error() > b.Error():
			return 1
		}
		return 0
	})
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("cast: registry check: %w", errors.Join(errs...))
}
