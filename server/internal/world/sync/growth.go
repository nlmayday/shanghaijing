package sync

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Cultivation is e's CultivationState (P2-B09): the progress read from the
// database, nil until one was loaded. SelfState.cultivation and the
// CultivationChanged and RealmNodeChanged events carry it.
func Cultivation(e *entity.Entity) *pb.CultivationState {
	if !e.Skills.ProgressLoaded {
		return nil
	}
	p := e.Skills.Progress
	return &pb.CultivationState{RealmNode: uint32(p.Node), Cultivation: p.Cultivation, CultivationRequired: p.Required,
		BreakthroughReady: p.Ready, NodeNameKey: p.NameKey, BreakthroughEnabled: p.Enabled, CultivationFull: p.Full, NextNode: uint32(p.Next),
		NextUnlockIds: slices.Clone(e.Skills.NextUnlocks)}
}
