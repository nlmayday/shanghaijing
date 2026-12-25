package world

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// RefreshAssets queues a reload of character c's asset view on its map loop
// (05_technology/02 §1.1 passive credit: a kill settlement, a GM grant).
// It never blocks: a character in no map is WORLD_NOT_IN_MAP, a full loop
// queue WORLD_BUSY; a lost notice changes no facts.
func (s *Service) RefreshAssets(c port.CharacterID, kinds []pb.AssetViewKind) error {
	s.mu.Lock()
	p := s.present[c]
	s.mu.Unlock()
	if p == nil || p.in == nil {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", c)
	}
	sc := p.in.sc
	return p.in.z.Exec(func(zone.Tick) { sc.RefreshAssets(c, kinds) })
}

// RewardDelivered hands a quest submit committed outside any map loop
// (domain/reward's Deliverer: quests without a submit NPC) to the loop
// character c is on, which pushes the cultivation and reloads the views
// and the log (scene.RewardDelivered). It never blocks: a character in no
// map is WORLD_NOT_IN_MAP (it reads everything on its next join), a full
// loop queue WORLD_BUSY; a lost notice changes no facts.
func (s *Service) RewardDelivered(c port.CharacterID, res *pb.AssetCommandResult) error {
	s.mu.Lock()
	p := s.present[c]
	s.mu.Unlock()
	if p == nil || p.in == nil {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", c)
	}
	sc := p.in.sc
	return p.in.z.Exec(func(zone.Tick) { sc.RewardDelivered(c, res) })
}
