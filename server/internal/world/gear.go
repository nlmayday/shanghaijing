package world

import (
	"context"
	"log/slog"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Worn gear outside the loop (P2-B07): the B line reads it from the
// database; the loop only ever receives the result (scene.GearLoaded,
// scene.Compared), never waits for it.

// equipment is the gear reader in use.
func (s *Service) equipment() port.Equipment {
	if s.deps.Equipment == nil {
		return port.NoEquipment{}
	}
	return s.deps.Equipment
}

// gearWait bounds one read, like the other reads outside the loop.
func (s *Service) gearWait() time.Duration {
	return time.Duration(s.deps.Runtime.handoffWait) * time.Millisecond
}

// joinGear reads character c's gear before it enters the world: a join
// without it would restore the saved HP against a bare panel, so a failed
// read refuses the join (UNAVAILABLE).
func (s *Service) joinGear(ctx context.Context, c port.CharacterID) (port.Gear, error) {
	g, err := s.equipment().Gear(ctx, c)
	if err != nil {
		return port.Gear{}, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load gear of %d: %v", c, err)
	}
	return g, nil
}

// reloadGear reads character c's gear after a committed equip change, on
// its own goroutine, and hands it to the loop c is on now (it may have
// changed maps meanwhile). A failed read or a character in no map changes
// nothing; the next change or join reads again.
func (s *Service) reloadGear(c port.CharacterID) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
		defer cancel()
		g, err := s.equipment().Gear(ctx, c)
		if err != nil {
			s.deps.Log.Warn(ctx, "gear not reloaded", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
			return
		}
		s.mu.Lock()
		p := s.present[c]
		s.mu.Unlock()
		if p == nil || p.in == nil {
			return
		}
		in := p.in
		if err := in.z.Exec(func(t zone.Tick) { in.sc.GearLoaded(t, c, g, nil) }); err != nil {
			s.deps.Log.Warn(ctx, "gear not queued", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
		}
	}()
}

// compareItem reads the piece of comparison q and hands it to in's loop.
// A definite failure (*port.Error) answers its code, any other
// UNAVAILABLE.
func (s *Service) compareItem(in *instance, q scene.CompareRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
	defer cancel()
	p, err := s.equipment().Piece(ctx, q.Character, q.ItemID)
	var code pb.ErrorCode
	if err != nil {
		code = listCode(err)
		s.deps.Log.Warn(ctx, "compare piece not read", slog.Int64("character_id", int64(q.Character)),
			slog.String("request_id", q.RequestID), slog.String("error", err.Error()))
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.Compared(t, q, p, code) }); err != nil {
		s.deps.Log.Warn(ctx, "item compare not queued", slog.Int64("character_id", int64(q.Character)),
			slog.String("error", err.Error()))
	}
}
