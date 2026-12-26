// Package spawn runs a map's monster spawn pools (P1-A13; 02_requirements
// /10 §7, 09 §6, 03_content/10 §5.1): each pool tops up to its alive limit,
// a dead monster's replacement spawns a respawn window after the death, the
// hourly budget defers spawns when used up and never scales with the
// population, and spawn points are legal empty points of the pool's
// circles. Monsters are built from their template through the monster
// model (world/attrs.Monster, P1-A08) with the template's rank and move
// speed. Random draws come from RNG_GEN streams (02_requirements/05 §3.3).
// Map loop only.
package spawn

import (
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// hourMs is the length of the budget bucket (PER_HOUR_PER_LINE).
const hourMs num.Millis = 3_600_000

// Placement holds the spawn point rules (09 §6 第 2 条 and the safe-zone
// distance of P1-A13), read from WORLD-RUNTIME-V1 (DEC-2026-135①).
type Placement struct {
	// Clearance: no other living entity within this distance.
	Clearance num.Millimetres
	// SafeMargin: no point within this distance of a safe zone.
	SafeMargin num.Millimetres
	// Attempts is the number of random points tried per spawn and tick.
	Attempts int
}

// PlacementFrom reads world_runtime.spawn_clearance_m,
// spawn_safe_zone_margin_m and spawn_max_attempts.
func PlacementFrom(rt bind.WorldRuntime) Placement {
	return Placement{Clearance: rt.SpawnClearance, SafeMargin: rt.SpawnSafeZoneMargin, Attempts: int(rt.SpawnMaxAttempts)}
}

// Space is the map geometry placement checks (mapdata.Map implements it).
type Space interface {
	Standable(p geom.Pt) bool
	NearSafeZone(p geom.Pt, margin int64) bool
}

// Builder makes a living monster entity of template t at p.
type Builder interface {
	Monster(t Template, at geom.Pt) (entity.Entity, error)
}

// Config wires a spawner.
type Config struct {
	Pools     []Pool
	Templates map[string]Template
	Space     Space
	Builder   Builder
	Placement Placement
	// Seed separates this map instance's RNG_GEN events from others'.
	Seed uint64
	// Affixes is the variant affix table rare monsters draw from at spawn
	// (P2-A10, 10 §6); nil draws none.
	Affixes *affix.Set
}

// rankRare is the monster rank that draws a variant affix at spawn (10 §6:
// 稀有怪出生时从合法池抽1个词缀).
const rankRare = "RARE"

// pool is a pool's running state.
type pool struct {
	def     Pool
	ord     uint64
	alive   []entity.ID
	slot    []int          // point (circle index) of each alive monster, parallel to alive
	free    []int          // scratch: the points a spawn may draw from
	legal   []*affix.Affix // scratch: the affix draw's legal pool
	pending []num.Millis   // due times of the spawns owed (alive + pending = limit)
	bucket  num.Millis     // start of the budget hour
	used    int64          // spawns in that hour
	events  uint64         // RNG_GEN events drawn
	scale   num.RatioFP    // respawn window scale of a dev tuning; 0 = 1.0 (P1-S07)
	boss    bool           // a region boss pool: publishes its window (boss.go)
	diedAt  num.Millis     // when its last monster died (region boss pools)
}

// Spawner runs the pools of one map.
type Spawner struct {
	cfg     Config
	pools   []*pool
	started bool
	errs    uint64
	bossRev uint64 // moves when a region boss spawns or dies (boss.go)
}

// New returns a spawner; every pool's monsters must have templates.
func New(cfg Config) (*Spawner, error) {
	if cfg.Space == nil || cfg.Builder == nil {
		return nil, fmt.Errorf("%w: space and builder required", ErrConfig)
	}
	if pl := cfg.Placement; pl.Attempts <= 0 || pl.Clearance < 0 || pl.SafeMargin < 0 {
		return nil, fmt.Errorf("%w: placement %+v", ErrConfig, pl)
	}
	s := &Spawner{cfg: cfg}
	for i, p := range cfg.Pools {
		if err := p.validate(); err != nil {
			return nil, err
		}
		for _, m := range p.Monsters {
			t, ok := cfg.Templates[m]
			if !ok {
				return nil, fmt.Errorf("%w: pool %s monster %s has no template", ErrConfig, p.ID, m)
			}
			if p.Node != 0 && (p.Node < t.Node || p.Node > t.NodeHi) {
				return nil, fmt.Errorf("%w: pool %s spawn node %d outside %s's nodes %d–%d", ErrConfig, p.ID, p.Node, m, t.Node, t.NodeHi)
			}
		}
		if _, ok := cfg.Builder.(DummyBuilder); p.Dummies > 0 && !ok {
			return nil, fmt.Errorf("%w: pool %s has training dummies but the builder cannot build them", ErrConfig, p.ID)
		}
		s.pools = append(s.pools, &pool{def: p, ord: uint64(i + 1), boss: isBossPool(p, cfg.Templates)})
	}
	return s, nil
}

// Stats is one pool's state for tests and metrics.
type Stats struct {
	Alive, Pending int
	UsedThisHour   int64
	NextDue        num.Millis // 0 when nothing is owed
}

// Stats returns pool id's state.
func (s *Spawner) Stats(id string) (Stats, bool) {
	for _, p := range s.pools {
		if p.def.ID == id {
			st := Stats{Alive: len(p.alive), Pending: len(p.pending), UsedThisHour: p.used}
			for _, d := range p.pending {
				if st.NextDue == 0 || d < st.NextDue {
					st.NextDue = d
				}
			}
			return st, true
		}
	}
	return Stats{}, false
}

// Errors counts spawns the builder refused.
func (s *Spawner) Errors() uint64 { return s.errs }

// Step runs the pools at now over the map's entity table: monsters of a
// pool that died (or left the table) are removed and their replacements
// scheduled; owed spawns that are due spawn within the budget at a legal
// empty point. The first step fills every pool to its alive limit.
func (s *Spawner) Step(now num.Millis, ents *entity.Table) {
	for _, p := range s.pools {
		if !s.started {
			for range p.def.AliveLimit {
				p.pending = append(p.pending, now)
			}
			s.placeDummies(p, ents)
		}
		s.reap(p, now, ents)
		s.spawnDue(p, now, ents)
	}
	s.started = true
}

// reap drops the pool's dead monsters and schedules their replacements.
func (s *Spawner) reap(p *pool, now num.Millis, ents *entity.Table) {
	kept, keptSlot, dead := p.alive[:0], p.slot[:0], 0
	for i, id := range p.alive {
		e, ok := ents.Get(id)
		if ok && e.Alive {
			kept, keptSlot = append(kept, id), append(keptSlot, p.slot[i])
			continue
		}
		if ok {
			ents.Remove(id)
		}
		dead++
	}
	p.alive, p.slot = kept, keptSlot
	if dead > 0 && p.boss {
		p.diedAt = now
		s.bossRev++
	}
	// A replacement is owed per death while the pool is under its limit
	// (always, unless a dev tuning lowered the limit, P1-S07).
	for range min(dead, p.def.AliveLimit-len(p.alive)-len(p.pending)) {
		p.pending = append(p.pending, now+s.window(p))
	}
}

// window draws a respawn delay in [Lo, Hi] (RNG_GEN), scaled by a dev
// tuning's respawn scale (floored).
func (s *Spawner) window(p *pool) num.Millis {
	w := p.def.Window
	return s.scaled(p, w.Lo+num.Millis(s.stream(p).Uint64N(uint64(w.Hi-w.Lo)+1)))
}

// stream is the next RNG_GEN stream of p: one generation event per draw
// group, numbered per pool within the map instance.
func (s *Spawner) stream(p *pool) *rng.Source {
	p.events++
	return rng.NewGen((s.cfg.Seed^p.ord<<40)+p.events, 0)
}

// spawnDue spawns the owed monsters that are due, earliest first.
func (s *Spawner) spawnDue(p *pool, now num.Millis, ents *entity.Table) {
	for i := 0; i < len(p.pending); {
		due := p.pending[i]
		if due > now {
			i++
			continue
		}
		if b := now / hourMs * hourMs; b != p.bucket {
			p.bucket, p.used = b, 0
		}
		if p.used >= p.def.Budget {
			p.pending[i] = p.bucket + hourMs // DEFER to the next hour
			i++
			continue
		}
		if !s.spawnOne(p, ents) {
			i++ // no legal point now: try again next step
			continue
		}
		p.used++
		p.pending = append(p.pending[:i], p.pending[i+1:]...)
	}
}

// spawnOne places one monster of the pool and reports whether it did.
func (s *Spawner) spawnOne(p *pool, ents *entity.Table) bool {
	r := s.stream(p)
	t := s.cfg.Templates[p.def.Monsters[r.IntN(len(p.def.Monsters))]].At(p.def.Node)
	at, point, ok := s.place(p, r, ents)
	if !ok {
		return false
	}
	e, err := s.cfg.Builder.Monster(t, at)
	if err != nil {
		s.errs++
		return false
	}
	e.Home = entity.Home{Pool: p.def.ID, Pos: at, ReturnRadius: p.def.ReturnRadius, Route: p.def.Route}
	if len(p.def.Route) > 0 {
		e.Mob.Patrol, e.Mob.PatrolNext = p.def.Route, point
	}
	if err := s.drawAffix(p, t, r, &e); err != nil {
		s.errs++
		return false
	}
	added, err := ents.Add(e)
	if err != nil {
		s.errs++
		return false
	}
	p.alive, p.slot = append(p.alive, added.ID), append(p.slot, point)
	if p.boss {
		s.bossRev++
	}
	return true
}

// placeDummies puts the pool's training dummies at legal points of its
// circles (dev training spot); they revive in place and are not tracked
// by the pool. A dummy with no legal point is counted as an error.
func (s *Spawner) placeDummies(p *pool, ents *entity.Table) {
	db, _ := s.cfg.Builder.(DummyBuilder)
	for range p.def.Dummies {
		at, _, ok := s.place(p, s.stream(p), ents)
		if !ok {
			s.errs++
			continue
		}
		e, err := db.TrainingDummy(at, p.def.DummyHP)
		if err != nil {
			s.errs++
			continue
		}
		e.Revives = true
		if _, err := ents.Add(e); err != nil {
			s.errs++
		}
	}
}

// place draws points in the pool's circles until one is legal: inside the
// circle, standable, away from safe zones, from every living entity and,
// with a min spacing, from the pool's own living monsters (ISS-305④). A
// one-per-point pool draws only among its empty points. It returns the
// point and the index of its circle, and gives up after Attempts draws;
// the caller retries on a later step.
func (s *Spawner) place(p *pool, r *rng.Source, ents *entity.Table) (geom.Pt, int, bool) {
	pl := s.cfg.Placement
	margin := int64(pl.SafeMargin)
	if p.def.SafeMargin > 0 {
		margin = int64(p.def.SafeMargin) // the tutorial pool's own margin (ISS-330)
	}
	sp := int64(p.def.MinSpacing)
	free := p.freePoints()
	if len(free) == 0 {
		return geom.Pt{}, 0, false
	}
	best, bestIdx, bestGap, found := geom.Pt{}, 0, int64(-1), false
	for range pl.Attempts {
		ci := free[r.IntN(len(free))]
		c := p.def.Circles[ci]
		d := 2*c.RadiusMM + 1
		pt := geom.Pt{X: c.Center.X - c.RadiusMM + int64(r.Uint64N(uint64(d))), Y: c.Center.Y - c.RadiusMM + int64(r.Uint64N(uint64(d)))}
		if !geom.InCircle(c.Center, c.RadiusMM, pt) || !s.cfg.Space.Standable(pt) || s.cfg.Space.NearSafeZone(pt, margin) {
			continue
		}
		if !s.clear(pt, ents) {
			continue
		}
		if sp <= 0 {
			return pt, ci, true
		}
		// With a min spacing, keep the spaced draw nearest to the pool's
		// monsters: new monsters settle snugly against the others, which
		// packs the circle far tighter than taking the first spaced draw,
		// so a band fills to its limit instead of jamming a few short.
		if gap := s.poolGap(p, pt, ents); gap >= sp*sp && (bestGap < 0 || gap < bestGap) {
			best, bestIdx, bestGap, found = pt, ci, gap, true
		}
	}
	return best, bestIdx, found
}

// freePoints lists the circle indices a spawn of p may draw from: every
// circle, or for a one-per-point pool only those no living monster of the
// pool holds. It reuses the pool's scratch slice (map loop only).
func (p *pool) freePoints() []int {
	p.free = p.free[:0]
	for i := range p.def.Circles {
		if !p.def.OnePerPoint || !slices.Contains(p.slot, i) {
			p.free = append(p.free, i)
		}
	}
	return p.free
}

// poolGap is the distance² from pt to the nearest living monster of the
// pool (other pools are not held off); MaxInt64 when there is none.
func (s *Spawner) poolGap(p *pool, pt geom.Pt, ents *entity.Table) int64 {
	gap := int64(math.MaxInt64)
	for _, id := range p.alive {
		if e, ok := ents.Get(id); ok && e.Alive {
			gap = min(gap, geom.Dist2(e.Move.Pos(), pt))
		}
	}
	return gap
}

// clear reports no living entity within the clearance of pt.
func (s *Spawner) clear(pt geom.Pt, ents *entity.Table) bool {
	c := int64(s.cfg.Placement.Clearance)
	for _, e := range ents.All() {
		if e.Alive && geom.Dist2(e.Move.Pos(), pt) < c*c {
			return false
		}
	}
	return true
}
