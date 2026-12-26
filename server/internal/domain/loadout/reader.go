package loadout

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/persist/loadoutdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// Saved is a character's committed loadout as the world restores it.
// Found is false when the character has no row: the class's first manual,
// no saved bar (the world fills it) and no switch used.
type Saved struct {
	Version int64
	Found   bool
	Manual  build.ManualID
	Bar     []build.SkillID // slot order, empty slots as ""
	Switch  rrealm.SwitchState
}

// Reader reads a character's loadout in a read-only snapshot (outside
// every map loop: on entering the world and after a committed change).
type Reader struct {
	pool  *pgxpool.Pool
	rules Rules
}

// NewReader reads through pool with the bound rules.
func NewReader(pool *pgxpool.Pool, rules Rules) Reader { return Reader{pool: pool, rules: rules} }

// Read reads character's loadout.
func (r Reader) Read(ctx context.Context, character int64) (Saved, error) {
	var s Saved
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(q pgx.Tx) error {
			row, err := loadoutdb.Read(ctx, q, character)
			if err != nil {
				return err
			}
			if row.Version > 0 {
				s = saved(row)
				return nil
			}
			class, err := loadoutdb.Class(ctx, q, character)
			if err != nil {
				return err
			}
			m, ok := r.rules.DefaultManual(build.ClassID(class))
			if !ok {
				return fmt.Errorf("loadout: class %q of %d has no manual", class, character)
			}
			s = Saved{Manual: m}
			return nil
		})
	if err != nil {
		return Saved{}, fmt.Errorf("loadout of %d: %w", character, err)
	}
	return s, nil
}

func saved(row loadoutdb.Row) Saved {
	s := Saved{Version: row.Version, Found: true, Manual: build.ManualID(row.Manual), Switch: switchState(row)}
	for _, id := range row.Bar {
		s.Bar = append(s.Bar, build.SkillID(id))
	}
	return s
}
