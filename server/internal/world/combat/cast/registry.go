package cast

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// CheckRegistry reports configuration that names a behaviour or handler
// key the registry does not hold (P1-A17): every non-empty
// skills.behavior_id and effects.handler_id must be registered. The error
// lists each missing key once with the rows naming it, sorted. It also
// reports a directional single-target skill without movement_rule: its
// target is the first enemy stopping its displacement (DEC-2026-143).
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

// HandlerNormalCleanse is the handler key of the normal cleanse (05
// §7.0.1 普通净化, P2-A04): a kernel primitive, not a content module. Its
// row's flat_value is how many statuses one application removes.
const HandlerNormalCleanse = "normal_cleanse"

// KernelHandler reports a handler key the kernel implements itself: the
// content registry need not (and does not) provide it.
func KernelHandler(k string) bool {
	return k == HandlerNormalCleanse || k == HandlerPhantoms || k == HandlerReturnPoint
}

// HandlerPhantoms is the handler key of a boss's phantom decoys (P2-A11,
// 02_requirements/10 §5 W01; scene/phantom.go): flat_value phantoms of the
// caster for duration_ms, applied by the generic behaviour at the commit.
const HandlerPhantoms = "phantom_decoys"

// check reports the unregistered keys of the skills and effects rows in
// scope (nil: every row).
func check(src bind.Source, reg *api.Registry, skills, effects map[string]bool) error {
	if reg == nil {
		reg = api.NewRegistry()
	}
	var errs []error
	for _, r := range src.ActiveRows("skill/skills") {
		inScope := skills == nil || skills[str(r["id"])]
		if inScope && directionalSingle(r) && str(r["movement_rule"]) == "" {
			errs = append(errs, fmt.Errorf("skills %s: directional single-target skill without movement_rule has no target (DEC-2026-143)",
				str(r["id"])))
		}
		if k := str(r["behavior_id"]); k != "" && inScope {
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
		if k := str(r["handler_id"]); k != "" && !KernelHandler(k) && (effects == nil || effects[str(r["id"])]) {
			if _, ok := reg.Effect(api.HandlerID(k)); !ok {
				errs = append(errs, fmt.Errorf("effects %s: handler_id %q is not registered", str(r["id"]), k))
			}
		}
	}
	return joined(errs)
}

// directionalSingle: a skill aimed at a direction with a single-target
// shape. Its target is the first enemy that stops its displacement
// (DEC-2026-143), so it needs a movement_rule.
func directionalSingle(r map[string]any) bool {
	return aimKinds[str(r["target_rule"])] == pb.SkillAimKind_SKILL_AIM_KIND_DIRECTION && str(r["shape"]) == "SINGLE"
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
