package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The GM realm node set on the map loop (ISS-408 后续，总指挥裁定
// 2026-12-31): GM_SET_REALM_NODE commits outside every loop and, in the
// same transaction, moves the node, refits the saved bar (and below the
// manual open node resets the manual) and resets the container
// capacities. The world reads the progress and the loadout outside the
// loop and hands both here; the capacities are reread through the asset
// kernel's container view.

// realmReloadViews are the asset views a node set changes (capacities).
var realmReloadViews = []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS}

// RealmReloaded applies character c's progress and loadout read after a
// committed GM node set, each only when newer than the one the loop holds
// (ProgressLoaded, LoadoutLoaded), and asks for its container view. A
// character with no saved loadout gets the default bar of its new node
// again (the kernel starts such a bar from the stored node, ISS-351). A
// character no longer here changes nothing.
func (s *Scene) RealmReloaded(t zone.Tick, c port.CharacterID, p port.Progress, l port.SavedLoadout) {
	s.ProgressLoaded(t, c, p, GrowthCause{}, nil)
	e, ok := s.ents.ByCharacter(c)
	if !ok {
		return
	}
	switch {
	case l.Found:
		s.LoadoutLoaded(t, c, l, nil)
	case !e.Skills.LoadoutSaved && s.cfg.Skills != nil:
		held := e.SkillView // fillBar rebuilds the view; the player still holds this one
		e.Skills.Bar = nil
		s.fillBar(e)
		e.SkillView = held
		s.skillsChanged(t, e)
	}
	s.RefreshAssets(c, realmReloadViews)
}
