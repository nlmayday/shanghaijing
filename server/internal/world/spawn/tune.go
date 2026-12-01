package spawn

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// Tuning is a pool's dev tuning in effect (GM SetSpawnTuning, P1-S07).
type Tuning struct {
	AliveLimit   int
	RespawnScale num.RatioFP
}

// Tune sets pool id's alive limit (0 keeps it) and the scale of its
// respawn window (0 keeps it; RatioScale is the configured window) for this
// map instance, in memory only (dev environments, P1-S07). A raised limit
// owes the difference at once; a lowered one drops owed spawns above it but
// removes no living monster, so the pool shrinks as its monsters die. It
// reports the tuning in effect, or false for a pool the map does not run.
func (s *Spawner) Tune(id string, aliveLimit int, scale num.RatioFP) (Tuning, bool) {
	for _, p := range s.pools {
		if p.def.ID != id {
			continue
		}
		if scale > 0 {
			p.scale = scale
		}
		if aliveLimit > 0 {
			p.def.AliveLimit = aliveLimit
			s.retarget(p)
		}
		return Tuning{AliveLimit: p.def.AliveLimit, RespawnScale: p.windowScale()}, true
	}
	return Tuning{}, false
}

// retarget brings the owed spawns to the alive limit: missing ones are due
// at once (before the first step the fill does it), extra ones are dropped
// latest first.
func (s *Spawner) retarget(p *pool) {
	if !s.started {
		return
	}
	for len(p.alive)+len(p.pending) < p.def.AliveLimit {
		p.pending = append(p.pending, 0)
	}
	for len(p.pending) > 0 && len(p.alive)+len(p.pending) > p.def.AliveLimit {
		last := 0
		for i, d := range p.pending {
			if d > p.pending[last] {
				last = i
			}
		}
		p.pending = append(p.pending[:last], p.pending[last+1:]...)
	}
}

// windowScale is the pool's respawn window scale (1.0 unless tuned).
func (p *pool) windowScale() num.RatioFP {
	if p.scale > 0 {
		return p.scale
	}
	return num.RatioOne
}
