package persist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// WorldStateStore implements the world's port.StateStore on the
// character_world_state table (README §5.6, P1-B09): Save is a whole-row
// upsert in one statement (one transaction) that never lets an older
// snapshot overwrite a newer one; Load tells "no row" (never entered) from
// a database failure. It is called outside the map loops only.
type WorldStateStore struct {
	pool *pgxpool.Pool
	clk  clock.Clock
}

var _ port.StateStore = (*WorldStateStore)(nil)

// NewWorldStateStore returns a store on pool; clk stamps updated_at.
func NewWorldStateStore(pool *pgxpool.Pool, clk clock.Clock) *WorldStateStore {
	return &WorldStateStore{pool: pool, clk: clk}
}

// Load implements port.StateStore. Cooldowns come back sorted by key;
// statuses and shields come back as saved (nil when there are none).
func (s *WorldStateStore) Load(ctx context.Context, c port.CharacterID) (port.CharacterState, bool, error) {
	st := port.CharacterState{Character: c}
	var (
		mapID                 string
		cds, statuses, shield []byte
		at                    time.Time
	)
	err := s.pool.QueryRow(ctx, `SELECT map_id, pos_x_mm, pos_y_mm, hp, mp, cooldowns, statuses, shields, snapshot_at
		FROM character_world_state WHERE character_id = $1`, int64(c)).
		Scan(&mapID, &st.PosXMM, &st.PosYMM, &st.HP, &st.MP, &cds, &statuses, &shield, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return port.CharacterState{}, false, nil
	}
	if err != nil {
		return port.CharacterState{}, false, fmt.Errorf("persist: load world state %d: %w", c, err)
	}
	st.Map, st.SnapshotUnixMs = port.MapID(mapID), at.UnixMilli()
	if err = decodeTimed(&st, cds, statuses, shield); err != nil {
		return port.CharacterState{}, false, fmt.Errorf("persist: load world state %d: %w", c, err)
	}
	return st, true, nil
}

// Save implements port.StateStore: the row is replaced as a whole unless
// the stored snapshot_at is newer or equal. Cooldowns that have expired at
// the snapshot time are dropped (README §5.6); statuses and shields are
// stored verbatim (00019; the world drops the expired ones when it
// restores them).
func (s *WorldStateStore) Save(ctx context.Context, st port.CharacterState) (bool, error) {
	cds, statuses, shields, err := encodeTimed(st)
	if err != nil {
		return false, fmt.Errorf("persist: save world state %d: %w", st.Character, err)
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO character_world_state
		(character_id, map_id, pos_x_mm, pos_y_mm, hp, mp, cooldowns, statuses, shields, snapshot_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (character_id) DO UPDATE SET map_id = EXCLUDED.map_id, pos_x_mm = EXCLUDED.pos_x_mm,
			pos_y_mm = EXCLUDED.pos_y_mm, hp = EXCLUDED.hp, mp = EXCLUDED.mp, cooldowns = EXCLUDED.cooldowns,
			statuses = EXCLUDED.statuses, shields = EXCLUDED.shields,
			snapshot_at = EXCLUDED.snapshot_at, updated_at = EXCLUDED.updated_at
		WHERE character_world_state.snapshot_at < EXCLUDED.snapshot_at`,
		int64(st.Character), string(st.Map), st.PosXMM, st.PosYMM, st.HP, st.MP, cds, statuses, shields,
		time.UnixMilli(st.SnapshotUnixMs).UTC(), s.clk.Now().UTC())
	if err != nil {
		return false, fmt.Errorf("persist: save world state %d: %w", st.Character, err)
	}
	return tag.RowsAffected() == 1, nil
}

// encodeTimed encodes the three timed columns of st.
func encodeTimed(st port.CharacterState) (cds, statuses, shields []byte, err error) {
	if cds, err = encodeCooldowns(st.Cooldowns, st.SnapshotUnixMs); err != nil {
		return nil, nil, nil, err
	}
	if statuses, err = encodeList(st.Statuses); err != nil {
		return nil, nil, nil, fmt.Errorf("statuses: %w", err)
	}
	if shields, err = encodeList(st.Shields); err != nil {
		return nil, nil, nil, fmt.Errorf("shields: %w", err)
	}
	return cds, statuses, shields, nil
}

// decodeTimed fills st's cooldowns, statuses and shields.
func decodeTimed(st *port.CharacterState, cds, statuses, shields []byte) error {
	var err error
	if st.Cooldowns, err = decodeCooldowns(cds); err != nil {
		return err
	}
	if st.Statuses, err = decodeList[port.Status](statuses); err != nil {
		return fmt.Errorf("statuses: %w", err)
	}
	if st.Shields, err = decodeList[port.Shield](shields); err != nil {
		return fmt.Errorf("shields: %w", err)
	}
	return nil
}

// encodeList writes a JSON array ([] for none, never null: the column is
// CHECKed to hold an array).
func encodeList[T any](v []T) ([]byte, error) {
	if len(v) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(v)
}

// decodeList reads a JSON array; an empty one is nil.
func decodeList[T any](b []byte) ([]T, error) {
	var out []T
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// encodeCooldowns writes {"<key>": <expiry unix ms>}, live entries only.
func encodeCooldowns(cds []port.Cooldown, atMs int64) ([]byte, error) {
	m := make(map[string]int64, len(cds))
	for _, cd := range cds {
		if cd.ExpiresUnixMs > atMs {
			m[cd.Key] = cd.ExpiresUnixMs
		}
	}
	return json.Marshal(m)
}

func decodeCooldowns(b []byte) ([]port.Cooldown, error) {
	var m map[string]int64
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("cooldowns: %w", err)
	}
	if len(m) == 0 {
		return nil, nil
	}
	out := make([]port.Cooldown, 0, len(m))
	for k, v := range m {
		out = append(out, port.Cooldown{Key: k, ExpiresUnixMs: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}
