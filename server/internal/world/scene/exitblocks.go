package scene

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Exit blocked states (ISS-273①): world/portals.blocked_states names the
// states that keep a player from taking an exit. Each system registers its
// own state when it is built (the check and the code the player is told);
// the engine walks the exit's resolved list and never branches on a state
// name. Assembly resolves every configured name against the registry and
// fails on a name nobody registered, as unknown NPC state requirements do.
//
// Registered today: IN_COMBAT. The others the schema allows (GRAY_NAME,
// RED_NAME, IN_CAVE, EXTRACTING, CARRYING_PENDING_LOOT, IN_MATCH,
// ESCORTING_KEY_NPC, TRADE_TXN, MAP_CLOSING) join with their systems.

// BlockedInCombat is the combat blocked state (05 §2.2 combat state).
const BlockedInCombat = "IN_COMBAT"

// ExitBlock is one registered blocked state.
type ExitBlock struct {
	// State is the blocked_states value.
	State string
	// Code is what the player walking into the exit is told.
	Code pb.ErrorCode
	// Holds reports that e is in the state now (on the map's loop; it
	// must not block).
	Holds func(*Scene, *entity.Entity) bool
}

// ExitBlocks is the blocked state registry. Register only during assembly:
// the scenes read it afterwards without locks.
type ExitBlocks struct {
	byState map[string]ExitBlock
}

// NewExitBlocks returns an empty registry.
func NewExitBlocks() *ExitBlocks { return &ExitBlocks{byState: map[string]ExitBlock{}} }

// DefaultExitBlocks returns a registry with the states of the systems built
// so far.
func DefaultExitBlocks() *ExitBlocks {
	r := NewExitBlocks()
	r.byState[BlockedInCombat] = ExitBlock{State: BlockedInCombat, Code: pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT,
		Holds: func(s *Scene, e *entity.Entity) bool { return s.InCombat(e) }}
	return r
}

// Register adds b; an empty name, a missing check or code, or a state
// already registered is refused.
func (r *ExitBlocks) Register(b ExitBlock) error {
	switch {
	case b.State == "":
		return fmt.Errorf("scene: exit block without a state name")
	case b.Holds == nil || b.Code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED:
		return fmt.Errorf("scene: exit block %s without a check or an error code", b.State)
	}
	if _, dup := r.byState[b.State]; dup {
		return fmt.Errorf("scene: exit block %s registered twice", b.State)
	}
	r.byState[b.State] = b
	return nil
}

// Resolve returns the registered blocks of states, in order; a state not
// registered is an error.
func (r *ExitBlocks) Resolve(states []string) ([]ExitBlock, error) {
	out := make([]ExitBlock, 0, len(states))
	for _, st := range states {
		b, ok := r.byState[st]
		if !ok {
			return nil, fmt.Errorf("blocked state %q is not registered by any system", st)
		}
		out = append(out, b)
	}
	return out, nil
}

// exitBlocked is the code of the first of x's blocked states e is in, 0
// when none holds.
func (s *Scene) exitBlocked(e *entity.Entity, x *Exit) pb.ErrorCode {
	for _, b := range x.Blocks {
		if b.Holds(s, e) {
			return b.Code
		}
	}
	return 0
}
