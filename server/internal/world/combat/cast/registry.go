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
//
// Not wired into start-up or data-check yet: the formal effects rows name
// handler keys (consume_target_status_bonus, ...) that F02 registers.
func CheckRegistry(src bind.Source, reg *api.Registry) error {
	if reg == nil {
		reg = api.NewRegistry()
	}
	var errs []error
	for _, r := range src.ActiveRows("skill/skills") {
		if k := str(r["behavior_id"]); k != "" {
			if _, ok := reg.Skill(api.BehaviorID(k)); !ok {
				errs = append(errs, fmt.Errorf("skills %s: behavior_id %q is not registered", str(r["id"]), k))
			}
		}
	}
	for _, r := range src.ActiveRows("skill/effects") {
		if k := str(r["handler_id"]); k != "" {
			if _, ok := reg.Effect(api.HandlerID(k)); !ok {
				errs = append(errs, fmt.Errorf("effects %s: handler_id %q is not registered", str(r["id"]), k))
			}
		}
	}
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
