package world

import (
	"context"
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Manual and skill bar outside the loop (P2-A09): the committed loadout
// lives in the database (domain/loadout); the world reads it before a join
// and after a committed SKILL_LOADOUT_SET or MANUAL_SWITCH and hands the
// result to the loop (scene.LoadoutLoaded), never waiting on it there.

// loadouts is the loadout reader in use.
func (s *Service) loadouts() port.Loadouts {
	if s.deps.Loadouts == nil {
		return port.NoLoadouts{}
	}
	return s.deps.Loadouts
}

// joinLoadout reads character c's committed loadout before it enters the
// world and puts it into the arrival: a join without it would show the
// wrong manual and bar, so a failed read refuses the join (UNAVAILABLE).
// No saved loadout keeps the class's first manual and the bar filled on
// entering.
func (s *Service) joinLoadout(ctx context.Context, c port.CharacterID, a *scene.Arrival) error {
	l, err := s.loadouts().Loadout(ctx, c)
	if err != nil {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load skill loadout of %d: %v", c, err)
	}
	if l.Found {
		scene.PutSaved(&a.Loadout, l)
	}
	return nil
}

// reloadLoadout reads character c's loadout after a committed change, on
// its own goroutine, and hands it to the loop c is on now. A failed read
// or a character in no map changes nothing; the next change or join reads
// again.
func (s *Service) reloadLoadout(c port.CharacterID) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
		defer cancel()
		l, err := s.loadouts().Loadout(ctx, c)
		if err != nil {
			s.deps.Log.Warn(ctx, "skill loadout not reloaded", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
			return
		}
		s.mu.Lock()
		p := s.present[c]
		s.mu.Unlock()
		if p == nil || p.in == nil {
			return
		}
		in := p.in
		if err := in.z.Exec(func(t zone.Tick) { in.sc.LoadoutLoaded(t, c, l, nil) }); err != nil {
			s.deps.Log.Warn(ctx, "skill loadout not queued", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
		}
	}()
}
