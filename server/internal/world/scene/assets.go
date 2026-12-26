package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// assetCommand hands an asset payload of player e to the asset gateway
// (P2-B04) and reports whether it was one.
func (s *Scene) assetCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	if s.cfg.Assets == nil || e.Kind != entity.Player {
		return false
	}
	return s.cfg.Assets.Handle(t.Seq, cmd)
}

// assetReplies sends the asset kernel answers that came back since the
// last tick.
func (s *Scene) assetReplies(t zone.Tick) {
	if s.cfg.Assets != nil {
		s.cfg.Assets.Drain(t.Seq)
	}
}

// RefreshAssets reloads player c's asset view and pushes it (a passive
// credit's refresh notice, 05_technology/02 §1.1), followed by the ledger
// rows the credit committed (P2-C12b). Call it on the loop.
func (s *Scene) RefreshAssets(c port.CharacterID, kinds []pb.AssetViewKind, entries ...*pb.WalletEntryView) {
	if s.cfg.Assets == nil {
		return
	}
	if _, ok := s.ents.ByCharacter(c); ok {
		s.cfg.Assets.Refresh(c, kinds, entries...)
	}
}
