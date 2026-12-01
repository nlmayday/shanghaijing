package scene

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Test range observation and control on the scene (P1-A20): the random
// control of the settlements (TR-21), the shield settlement records (rule
// D2) and the attribute source panel (TR-15, 02_requirements/05 §10.5).

// ErrRangeOnly: a test range control asked of a scene that is not a test
// range (the world answers GM_RANGE_ONLY before it gets here; the scene
// refuses as well, so no other path can force a result on an open map).
var ErrRangeOnly = errors.New("scene: test range only")

// SetRandomControl sets the random control of the scene's settlements
// (fixed seed, forced crit or no crit); only a test range takes one.
func (s *Scene) SetRandomControl(c resolve.Control) error {
	if !s.cfg.TestRange {
		return ErrRangeOnly
	}
	if s.cfg.Resolver == nil {
		return fmt.Errorf("scene: no resolver")
	}
	s.cfg.Resolver.SetControl(c)
	return nil
}

// RandomControl is the random control in force (zero without a resolver).
func (s *Scene) RandomControl() resolve.Control {
	if s.cfg.Resolver == nil {
		return resolve.Control{}
	}
	return s.cfg.Resolver.Control()
}

// logShield hands a shield settlement to the ShieldLog output.
func (s *Scene) logShield(t zone.Tick, fr *frame, src, tgt *entity.Entity, effect string, in *combat.ShieldInput, res *combat.ShieldResult) {
	if s.cfg.ShieldLog == nil {
		return
	}
	root, skill, marked := s.rootOf(fr)
	d := resolve.ShieldDetail{EventID: root, Source: src.ID, Target: tgt.ID, Skill: skill, Effect: effect, In: *in, Result: *res}
	s.cfg.ShieldLog(t, &d, marked || gmMarked(src) || gmMarked(tgt) || s.cfg.TestRange)
}

// AttributePanel is e's attribute panel of layer with one audit row per
// source (§10.5) and the sources it was aggregated from; it aggregates on
// demand, off the tick path.
func (s *Scene) AttributePanel(e *entity.Entity, layer attr.Layer) (attr.Panel, []attr.Source, error) {
	if s.attrs == nil {
		return attr.Panel{}, nil, fmt.Errorf("scene: no attribute parameters")
	}
	return s.attrs.Panel(e, layer)
}
