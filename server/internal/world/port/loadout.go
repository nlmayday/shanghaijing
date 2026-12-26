package port

import (
	"context"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// SavedLoadout is a character's committed manual, skill bar and manual
// switch record (P2-A09; domain/loadout). Version is the row's version,
// raised by every committed change: a map loop applies a SavedLoadout only
// when it is newer than the one it holds. Found is false when the
// character has none yet: Manual is then its class's first manual, Bar is
// empty and the world fills it as before.
type SavedLoadout struct {
	Version uint64
	Found   bool
	Manual  build.ManualID
	Bar     []build.SkillID // slot order, empty slots as ""
	Switch  realm.SwitchState
}

// Loadouts reads a character's committed loadout (declared here, the
// adapter over domain/loadout is wired in cmd/shj-gameserver). The world
// calls it outside every map loop: when a character enters the world and
// after its committed SKILL_LOADOUT_SET or MANUAL_SWITCH.
type Loadouts interface {
	Loadout(ctx context.Context, c CharacterID) (SavedLoadout, error)
}

// NoLoadouts is the Loadouts of a world without the reader: nothing is
// saved, every character keeps its class's first manual and a filled bar.
type NoLoadouts struct{}

var _ Loadouts = NoLoadouts{}

// Loadout implements Loadouts.
func (NoLoadouts) Loadout(context.Context, CharacterID) (SavedLoadout, error) {
	return SavedLoadout{}, nil
}
