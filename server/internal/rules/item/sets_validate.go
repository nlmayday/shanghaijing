package item

import "github.com/nlmayday/shanghaijing/server/internal/rules/build"

// validateSets checks sets, uniques and effects (06_data/04 §6.5;
// 02_requirements/21 §9 items 4, 7): member slots exist, thresholds rise to
// the piece count, every referenced effect exists, uniques and sets never
// share an ID, and pricing parameters are present.
func (p Params) validateSets() error {
	effects := map[string]bool{}
	for _, e := range p.Effects {
		if e.Effect == "" || effects[e.Effect] {
			return invalid("effect %q empty or duplicated", e.Effect)
		}
		effects[e.Effect] = true
	}
	setIDs := map[build.SetID]bool{}
	for _, s := range p.Sets {
		if err := p.validateSet(s, effects); err != nil {
			return err
		}
		setIDs[s.Set] = true
	}
	for _, u := range p.Uniques {
		if setIDs[build.SetID(u.Unique)] {
			return invalid("unique %s shares an ID with a set", u.Unique)
		}
		if u.Effect != "" && !effects[u.Effect] {
			return invalid("unique %s effect %q missing", u.Unique, u.Effect)
		}
	}
	if len(p.Effects) > 0 && (p.Pricing.FunctionalEPU.Sign() <= 0 || p.Pricing.Aptitude <= 0 || p.Pricing.Grade == "") {
		return invalid("pricing parameters missing")
	}
	return nil
}

func (p Params) validateSet(s SetRow, effects map[string]bool) error {
	if s.Set == "" || len(s.Slots) != s.PieceCount || len(s.Thresholds) == 0 {
		return invalid("set %q members %d for %d pieces", s.Set, len(s.Slots), s.PieceCount)
	}
	for _, slot := range s.Slots {
		if _, err := p.slot(slot); err != nil {
			return invalid("set %s: %v", s.Set, err)
		}
	}
	prev := 0
	for _, th := range s.Thresholds {
		if th.Pieces <= prev || th.Pieces > s.PieceCount || !effects[th.Effect] {
			return invalid("set %s threshold %d effect %q", s.Set, th.Pieces, th.Effect)
		}
		prev = th.Pieces
	}
	return nil
}
