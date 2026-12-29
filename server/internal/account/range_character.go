//go:build shjrange

package account

import "context"

// CreateRangeCharacter is CreateCharacter for the local test range
// (shjrange build only, make range): it skips the "class open this phase"
// check so the range's test character can be any configured class. Every
// other check (name, slot, idempotency, unknown class) stays. The default
// build does not compile this file, so formal character creation cannot
// reach it.
func (s *Service) CreateRangeCharacter(ctx context.Context, p Principal, in CreateCharacterInput) (Character, error) {
	c, err := s.createCharacter(ctx, p, in, true)
	if err != nil {
		return Character{}, err
	}
	return s.cfg.Characters.cardMap(c), nil
}
