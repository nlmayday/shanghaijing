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
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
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
	// Spread keeps monsters chasing one target apart (follow-up of P1-A14;
	// placeholders, ISS-173). SpreadSlots = 0 switches it off.
	Spread Spread
	// Phases are the boss phase HP thresholds, descending, zeros unused
	// (02_requirements/10 §5: 70% and 35%; PhasesFrom).
	Phases [MaxPhaseThresholds]num.BPS
	// Contact is the least distance between a chasing monster and its
	// target when the monster strikes or takes a slot: the two body radii
	// added (world_runtime.body_radius_m + body_radius_monster_m, ISS-169),
	// so the bodies never overlap. 0 = no floor.
	Contact num.Millimetres
}

// Spread is the chase spacing: monsters that crowd each other while chasing
// the same target walk to a slot on a ring around it.
type Spread struct {
	// Slots is the number of slots on the ring (0 = no spreading).
	Slots int
	// Ring is the ring radius as a share of the skill's cast range, so a
	// monster on its slot is always inside its range.
	Ring num.BPS
	// Min is the least distance between two monsters chasing one target; a
	// monster closer than that to another one goes to its slot.
	Min num.Millimetres
}

// perSecond is the decay interval of a per-second decay rate
// (aggro_decay_per_s_bps): a unit, not a tunable.
const perSecond num.Millis = 1000

// maxSlots bounds Spread.Slots (the claimed slots of a target are one
// 64-bit mask).
const maxSlots = 64

// RulesFrom reads the rules from WORLD-RUNTIME-V1 (DEC-2026-136①): the
// threat decay, hysteresis and leash return are 02_requirements/10 §4's
// values; stuck detection, repath interval and decision budget are
// placeholders the configuration carries.
func RulesFrom(rt bind.WorldRuntime) (Rules, error) {
	r := Rules{
		Threat: combat.ThreatParams{DecayBPS: rt.AggroDecayPerSec, DecayInterval: perSecond, SwitchBPS: rt.AggroHysteresis,
			HealBPS: rt.ThreatHeal, TakenBPS: rt.ThreatTaken},
		OutOfZone: rt.LeashReturn,
		Stuck:     rt.StuckDetect,
		Repath:    rt.RepathInterval,
		Budget:    int(rt.AIDecisionBudget),
		Contact:   rt.BodyRadius + rt.BodyRadiusMonster, // players are the targets (DEC-2026-141③)
		Spread: Spread{Slots: int(rt.MobSpreadSlots), Ring: rt.MobSpreadRing,
			Min: 2 * rt.BodyRadiusMonster}, // two bodies side by side (DEC-2026-141③)
	}
	return r, r.Validate()
}

// Validate rejects rules the AI cannot run with.
func (r Rules) Validate() error {
	if err := r.Threat.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRules, err)
	}
	if r.OutOfZone <= 0 || r.Stuck <= 0 || r.Repath < 0 || r.Budget <= 0 || r.Contact < 0 {
		return fmt.Errorf("%w: %+v", ErrInvalidRules, r)
	}
	if !validPhases(r.Phases) {
		return fmt.Errorf("%w: boss phases %v", ErrInvalidRules, r.Phases)
	}
	if s := r.Spread; s.Slots < 0 || s.Slots > maxSlots || s.Min < 0 || s.Ring > 10000 || (s.Slots > 0 && (s.Ring == 0 || s.Min == 0)) {
		return fmt.Errorf("%w: spread %+v", ErrInvalidRules, s)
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
	// SightBlocked reports whether a map blocker cuts the sight line a→b,
	// the cast machine's line-of-sight test (units never block).
	SightBlocked(a, b geom.Pt) bool
	// SkillInfo is what the AI reads of a monster skill to choose it.
	SkillInfo(id build.SkillID) (SkillInfo, bool)
	// Cast submits a monster's skill on target through the cast state
	// machine: 0 when it started, otherwise the refusal's error code.
	Cast(e *entity.Entity, id build.SkillID, target entity.ID) pb.ErrorCode
	// Abort ends a monster's cast without effect.
	Abort(e *entity.Entity)
	// Engaged: player entered monster's threat table (05 §2.2).
	Engaged(monster, player *entity.Entity)
	// Place puts e at p on the server's initiative.
	Place(e *entity.Entity, p geom.Pt)
	// GaveUp: e gave up its fight and walks home (10 §4 leash
	// reset); the fight's first-hit ownership is cleared (10 §7).
	GaveUp(e *entity.Entity)
	// PhaseEntered: e's HP fell to a boss phase threshold this fight and
	// it entered phase (2..count) by crossing threshold (10 §5); called
	// once per phase, in order, never again before a leash reset. A leash
	// reset from phase 2 or later calls it once with phase 1 and threshold 0.
	PhaseEntered(e *entity.Entity, phase, count uint8, threshold num.BPS)
}

// Brain runs the monsters of one map.
type Brain struct {
	rules  Rules
	terr   move.Terrain
	pather Pather
	cursor entity.ID // the next monster to decide, round robin
	wps    []geom.Pt
	slots  []geom.Pt // unit vectors of the spread slots, dirScale = 1
	// cands and weights are the skill draw's scratch (no allocation per
	// decision once grown).
	cands   []int
	weights []uint64
}

// New returns a brain over terrain; pather nil walks straight lines only.
func New(r Rules, terr move.Terrain, p Pather) (*Brain, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &Brain{rules: r, terr: terr, pather: p, slots: slotDirs(r.Spread.Slots)}, nil
}

// Rules are the brain's rules.
func (b *Brain) Rules() Rules { return b.rules }
