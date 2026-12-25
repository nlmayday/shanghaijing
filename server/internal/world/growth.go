package world

import (
	"context"
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Realm growth outside the loop (P2-B09): the B line reads the progress
// from the database; the loop only ever receives the result
// (scene.ProgressLoaded), never waits for it. Same pattern as the gear
// (gear.go).

// growth is the progress reader in use.
func (s *Service) growth() port.Growth {
	if s.deps.Growth == nil {
		return port.NoGrowth{}
	}
	return s.deps.Growth
}

// joinProgress reads character c's progress before it enters the world
// and puts the arrival at its node: a join at the wrong node would build
// the panel and the skill book from the wrong bare body, so a failed read
// refuses the join (UNAVAILABLE). A world without the reader (Node 0)
// keeps the initial node.
func (s *Service) joinProgress(ctx context.Context, c port.CharacterID, a *scene.Arrival) error {
	p, err := s.growth().Progress(ctx, c)
	if err != nil {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load progress of %d: %v", c, err)
	}
	if p.Node < 1 {
		return nil
	}
	an, err := realm.Anchors(a.Realm.Params, p.Node)
	if err != nil {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "progress of %d: %v", c, err)
	}
	a.Loadout.Node, a.Realm.Node, a.Anchors = p.Node, p.Node, an
	a.Loadout.Progress, a.Loadout.ProgressLoaded = p, true
	a.Loadout.NextUnlocks = scene.NextUnlocks(s.deps.Runtime.unlocks, a.Loadout.Class, p.Node)
	return nil
}

// RefreshProgress rereads character c's progress after a growth change
// committed outside any map loop (P2-S06b: the GM realm node set) and
// hands it to the loop c is on, like a committed breakthrough. It never
// blocks: a character in no map is WORLD_NOT_IN_MAP (it reads the node on
// its next join); a lost notice changes no facts.
func (s *Service) RefreshProgress(c port.CharacterID) error {
	s.mu.Lock()
	p := s.present[c]
	s.mu.Unlock()
	if p == nil || p.in == nil {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", c)
	}
	s.reloadProgress(c, scene.GrowthCause{})
	return nil
}

// reloadProgress reads character c's progress after a committed growth
// change, on its own goroutine, and hands it to the loop c is on now. A
// failed read or a character in no map changes nothing; the next change
// or join reads again.
func (s *Service) reloadProgress(c port.CharacterID, why scene.GrowthCause) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
		defer cancel()
		p, err := s.growth().Progress(ctx, c)
		if err != nil {
			s.deps.Log.Warn(ctx, "progress not reloaded", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
			return
		}
		s.mu.Lock()
		pr := s.present[c]
		s.mu.Unlock()
		if pr == nil || pr.in == nil {
			return
		}
		in := pr.in
		if err := in.z.Exec(func(t zone.Tick) { in.sc.ProgressLoaded(t, c, p, why, nil) }); err != nil {
			s.deps.Log.Warn(ctx, "progress not queued", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
		}
	}()
}
