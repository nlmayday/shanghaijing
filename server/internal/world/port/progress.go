package port

import (
	"context"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Progress is a character's growth as the world uses it (P2-B09): the
// realm node the attribute providers and the skill book read, and the
// cultivation shown in CultivationState. Version is the
// character_progress version, which every committed change raises; a map
// loop applies a Progress only when it is newer than the one it holds, so
// the same snapshot delivered twice changes nothing.
type Progress struct {
	Version     uint64
	Node        build.Node
	Cultivation int64
	Required    int64      // to the next node; 0 on the last node
	Next        build.Node // the next node (CultivationState.next_node); 0 on the last node
	Ready       bool       // full at a boundary with the breakthrough entry open
	// Enabled: a realm boundary with the breakthrough entry open here
	// (CultivationState.breakthrough_enabled).
	Enabled bool
	// Full: a realm boundary whose requirement is met, entry open or not;
	// further cultivation is cut until the breakthrough
	// (CultivationState.cultivation_full).
	Full    bool
	NameKey string
}

// Growth reads a character's growth from the database (P2-B09; declared
// here, the adapter over domain/realm is wired in cmd/shj-gameserver). The
// world calls it outside every map loop: when a character enters the world
// and after a committed cultivation entry or breakthrough. Any error is a
// dependency failure.
type Growth interface {
	Progress(ctx context.Context, c CharacterID) (Progress, error)
}

// NoGrowth is the Growth of a world without the B line's reader: every
// character stays at the runtime's initial node (Node 0 means "not read").
type NoGrowth struct{}

var _ Growth = NoGrowth{}

// Progress implements Growth.
func (NoGrowth) Progress(context.Context, CharacterID) (Progress, error) { return Progress{}, nil }
