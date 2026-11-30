// Package ai is the monster behaviour of a map (P1-A14; 02_requirements/10
// §4, FR-MOB-002): a state machine per monster — idle at home, chasing
// and casting on the top of its threat table, walking home — driven once
// per tick in the AI phase within a decision budget. Monsters cast through
// the same cast state machine and damage pipeline as players (the host
// submits for them); the threat formulas are rules/combat's. Every method
// runs on the map loop.
package ai

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// ErrInvalidRules: a rule the AI cannot run with.
var ErrInvalidRules = errors.New("ai: invalid rules")

// Rules are the monster behaviour parameters besides the per-template
// distances (aggro_m, leash_m) and the pool's return radius.
type Rules struct {
	// Threat is the threat decay and target hysteresis (10 §4).
	Threat combat.ThreatParams
	// OutOfZone is how long a monster may stay outside its pool's return
	// circle (the legal combat zone) before it gives up (10 §4: 3 s).
	OutOfZone num.Millis
	// Stuck is how long a chase may make no progress before the monster
	// returns home (abnormal recovery).
	Stuck num.Millis
	// Repath is the least time between two paths towards a moving target.
	Repath num.Millis
	// Budget is the most monsters decided per tick; the rest keep their
	// motion and are decided in the following ticks (round robin).
	Budget int
}

// perSecond is the decay interval of a per-second decay rate
// (aggro_decay_per_s_bps): a unit, not a tunable.
const perSecond num.Millis = 1000

// RulesFrom reads the rules from WORLD-RUNTIME-V1 (DEC-2026-136①): the
// threat decay, hysteresis and leash return are 02_requirements/10 §4's
// values; stuck detection, repath interval and decision budget are
// placeholders the configuration carries.
func RulesFrom(rt bind.WorldRuntime) (Rules, error) {
	r := Rules{
		Threat:    combat.ThreatParams{DecayBPS: rt.AggroDecayPerSec, DecayInterval: perSecond, SwitchBPS: rt.AggroHysteresis},
		OutOfZone: rt.LeashReturn,
		Stuck:     rt.StuckDetect,
		Repath:    rt.RepathInterval,
		Budget:    int(rt.AIDecisionBudget),
	}
	return r, r.Validate()
}

// Validate rejects rules the AI cannot run with.
func (r Rules) Validate() error {
	if err := r.Threat.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRules, err)
	}
	if r.OutOfZone <= 0 || r.Stuck <= 0 || r.Repath < 0 || r.Budget <= 0 {
		return fmt.Errorf("%w: %+v", ErrInvalidRules, r)
	}
	return nil
}

// Pather finds a walkable polyline from a to b, both included
// (*nav.Finder implements it).
type Pather interface {
	Path(a, b geom.Pt, dst []geom.Pt) ([]geom.Pt, error)
}

// Host is what the AI reads and asks of the map (the scene implements it).
type Host interface {
	All() []*entity.Entity
	Entity(id entity.ID) (*entity.Entity, bool)
	InSafeZone(p geom.Pt) bool
	// SkillRange is a skill's cast range (0 = not limited).
	SkillRange(id build.SkillID) (num.Millimetres, bool)
	// Cast submits a monster's skill on target through the cast state
	// machine and reports whether it started.
	Cast(e *entity.Entity, id build.SkillID, target entity.ID) bool
	// Abort ends a monster's cast without effect.
	Abort(e *entity.Entity)
	// Engaged: player entered monster's threat table (05 §2.2).
	Engaged(monster, player *entity.Entity)
	// Place puts e at p on the server's initiative.
	Place(e *entity.Entity, p geom.Pt)
}

// Brain runs the monsters of one map.
type Brain struct {
	rules  Rules
	terr   move.Terrain
	pather Pather
	cursor entity.ID // the next monster to decide, round robin
	wps    []geom.Pt
}

// New returns a brain over terrain; pather nil walks straight lines only.
func New(r Rules, terr move.Terrain, p Pather) (*Brain, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &Brain{rules: r, terr: terr, pather: p}, nil
}

// Rules are the brain's rules.
func (b *Brain) Rules() Rules { return b.rules }
