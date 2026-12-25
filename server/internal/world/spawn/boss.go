package spawn

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// Region boss windows (P2-A11; 02_requirements/09 §6 item 5 妖王窗口公开，
// 精确点位只在出现后显示): a pool whose monsters are region bosses publishes
// its state to the whole map — alive, or respawning with the window its
// replacement falls in (death + respawn window Lo .. Hi, scaled like the
// draw by a dev tuning). The window carries no position: where the boss
// stands reaches a client only through its view once it has spawned.

// rankRegionBoss is the monster rank whose pools publish a window.
const rankRegionBoss = "REGION_BOSS"

// BossWindow is one region boss pool's public state.
type BossWindow struct {
	Pool, Template, NameKey string
	Alive                   bool
	// Opens and Closes bound the respawn of a dead boss (0 while alive).
	Opens, Closes num.Millis
}

// BossWindows appends the region boss pools' states to dst, in pool order.
func (s *Spawner) BossWindows(dst []BossWindow) []BossWindow {
	for _, p := range s.pools {
		if !p.boss {
			continue
		}
		t := s.cfg.Templates[p.def.Monsters[0]]
		w := BossWindow{Pool: p.def.ID, Template: t.ID, NameKey: t.NameKey, Alive: len(p.alive) > 0}
		if !w.Alive && p.diedAt > 0 {
			w.Opens, w.Closes = p.diedAt+s.scaled(p, p.def.Window.Lo), p.diedAt+s.scaled(p, p.def.Window.Hi)
		}
		dst = append(dst, w)
	}
	return dst
}

// BossRevision moves whenever a region boss spawns or dies; a scene
// re-sends the windows when it differs from the one it sent.
func (s *Spawner) BossRevision() uint64 { return s.bossRev }

// isBossPool reports a pool of region bosses.
func isBossPool(p Pool, tpl map[string]Template) bool {
	for _, m := range p.Monsters {
		if tpl[m].Rank == rankRegionBoss {
			return true
		}
	}
	return false
}

// scaled applies p's dev respawn scale to d (floored), as window does.
func (s *Spawner) scaled(p *pool, d num.Millis) num.Millis {
	if p.scale <= 0 || p.scale == num.RatioOne {
		return d
	}
	v, err := p.scale.Apply(int64(d), num.Floor)
	if err != nil {
		return d
	}
	return num.Millis(v)
}
