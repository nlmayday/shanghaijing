package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Region boss windows (P2-A11; 02_requirements/09 §6 item 5): the
// spawner's region boss pools publish their state (spawn.BossWindow); the
// scene tells every player on the map when it changes (a private
// RegionBossWindow per player, after the spawner's step) and puts the
// current states in every snapshot (WorldSnapshot.region_boss_windows).
// No coordinates go out: the boss's position reaches a client only through
// its view, once the boss has spawned.

// bossWindows broadcasts the windows when the spawner's revision moved
// (death phase, after the spawner's step).
func (s *Scene) bossWindows(t zone.Tick) {
	sp := s.cfg.Spawner
	if sp == nil || sp.BossRevision() == s.boss.rev {
		return
	}
	s.boss.rev = sp.BossRevision()
	s.boss.windows = sp.BossWindows(s.boss.windows[:0])
	if len(s.boss.windows) == 0 {
		return
	}
	for _, e := range s.ents.All() {
		if e.Kind != entity.Player || e.Conn == "" {
			continue
		}
		for _, w := range s.boss.windows {
			s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
				Msg: &pb.WorldEvent{Event: &pb.WorldEvent_RegionBossWindow{RegionBossWindow: windowMsg(w)}}})
		}
	}
}

// bossWindowSnapshot is the windows a snapshot carries (sync.Config
// .RegionBossWindows).
func (s *Scene) bossWindowSnapshot() []*pb.RegionBossWindow {
	if s.cfg.Spawner == nil {
		return nil
	}
	ws := s.cfg.Spawner.BossWindows(nil)
	out := make([]*pb.RegionBossWindow, len(ws))
	for i, w := range ws {
		out[i] = windowMsg(w)
	}
	return out
}

// windowMsg is the wire form of a region boss window.
func windowMsg(w spawn.BossWindow) *pb.RegionBossWindow {
	m := &pb.RegionBossWindow{PoolId: w.Pool, MonsterTemplateId: w.Template, NameKey: w.NameKey,
		State: pb.RegionBossState_REGION_BOSS_STATE_ALIVE}
	if !w.Alive {
		m.State = pb.RegionBossState_REGION_BOSS_STATE_RESPAWNING
		m.OpensAtUnixMs, m.ClosesAtUnixMs = int64(w.Opens), int64(w.Closes)
	}
	return m
}
