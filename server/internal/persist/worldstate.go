package persist

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// WorldStateStore implements the world's port.StateStore on the
// character_world_state table (README §5.6). P1-S04 empty implementation;
// P1-B09 writes the queries (whole-row upsert, older snapshots never
// overwrite newer ones, "no row" distinct from database errors).
type WorldStateStore struct {
	pool *pgxpool.Pool
}

var _ port.StateStore = (*WorldStateStore)(nil)

// NewWorldStateStore returns a store on pool.
func NewWorldStateStore(pool *pgxpool.Pool) *WorldStateStore {
	return &WorldStateStore{pool: pool}
}

// Load implements port.StateStore.
func (s *WorldStateStore) Load(_ context.Context, c port.CharacterID) (port.CharacterState, bool, error) {
	return port.CharacterState{}, false, fmt.Errorf("persist: load world state %d: %w (P1-S04 stub)", c, errors.ErrUnsupported)
}

// Save implements port.StateStore.
func (s *WorldStateStore) Save(_ context.Context, st port.CharacterState) (bool, error) {
	return false, fmt.Errorf("persist: save world state %d: %w (P1-S04 stub)", st.Character, errors.ErrUnsupported)
}
