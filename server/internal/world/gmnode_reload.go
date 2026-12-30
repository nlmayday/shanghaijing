package world

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ReloadRealm reads character c's progress and loadout now and applies
// them on c's loop before it returns (ISS-408 后续，总指挥裁定 2026-12-31:
// a GM realm node set committed outside every loop, the same way as
// ReloadGear). The reads run on the caller's goroutine (the GM handler,
// never a loop); the loop only receives the results
// (scene.RealmReloaded), which also rereads the container view
// (capacities) through the asset kernel and pushes the usual syncs
// (RealmNodeChanged, AttributesSync, SelfSkillsChanged, the asset view).
// A character in no map is (false, nil): it reads everything on its next
// join.
func (s *Service) ReloadRealm(ctx context.Context, c port.CharacterID) (bool, error) {
	in := s.presentIn(c)
	if in == nil {
		return false, nil
	}
	p, err := s.growth().Progress(ctx, c)
	if err != nil {
		return false, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load progress of %d: %v", c, err)
	}
	l, err := s.loadouts().Loadout(ctx, c)
	if err != nil {
		return false, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load skill loadout of %d: %v", c, err)
	}
	if _, err := onLoop(ctx, in.z, func(t zone.Tick) bool { in.sc.RealmReloaded(t, c, p, l); return true }); err != nil {
		return false, err
	}
	return true, nil
}
