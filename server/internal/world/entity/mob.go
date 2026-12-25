package entity

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
)

// MobState is a monster AI state (P1-A14): idle at home, chasing (and
// casting) its target, or walking home.
type MobState uint8

// Monster AI states.
const (
	MobIdle MobState = iota
	MobChase
	MobReturn
)

// ThreatEntry is one row of a monster's threat table (02_requirements/10
// §4), in combat.ThreatScale units.
type ThreatEntry struct {
	Source ID
	Threat int64
}

// Mob is a monster's behaviour component (P1-A14): its template's
// aggro and chase distances (monster_templates aggro_m, leash_m) and skills,
// and the AI's state. world/ai maintains it; a monster without Skills has
// no AI. Empty for players and dummies.
type Mob struct {
	Aggro, Leash num.Millimetres
	// Skills are the template's skill_ids in configuration order (shared
	// with the template, read only); the AI chooses among them (ISS-316).
	Skills []build.SkillID
	State  MobState
	// Phase is the boss phase reached this fight (02_requirements/10 §5;
	// 0 or 1 = the first): it only rises, and resets when the monster
	// leaves combat.
	Phase uint8
	// PhaseBPS are the boss phase HP thresholds a phased boss shows
	// (EntityAppearance.phase_thresholds_bps, P2-S07g; shared, read only),
	// nil for a monster without phased skills; PhaseChecked: the scene
	// has looked.
	PhaseBPS     []uint32
	PhaseChecked bool
	// Draws numbers the AI's weighted skill draws (the RNG stream seq).
	Draws uint64
	// Threat is the threat table in the order sources entered it.
	Threat []ThreatEntry
	Target ID
	// FirstHit is the first player that dealt effective damage since the
	// monster last left combat (P2 loot attribution; P1 records only).
	FirstHit ID
	// DecayAt is when the next threat decay interval ends.
	DecayAt num.Millis
	// OutSince is when the monster left its legal zone; Out says it is out.
	Out      bool
	OutSince num.Millis
	// StuckPos and StuckSince detect a chase that makes no progress.
	StuckPos   geom.Pt
	StuckSince num.Millis
	// PathAt and PathGoal are the time and goal of the last path.
	PathAt   num.Millis
	PathGoal geom.Pt
	// MoveSeq numbers the AI's own move intents to the mover.
	MoveSeq uint32
	// Slot is the monster's spread slot round Target plus one (0 = none),
	// valid while SlotTarget is the current Target.
	Slot       uint8
	SlotTarget ID
	// SlotWalk: the current path leads to the slot, not to the target.
	SlotWalk bool
	// Patrol is a rare monster's patrol route (P2-A10, 03_content/10 §5.1;
	// shared with its pool, read only): idle, it walks the vertices back and
	// forth. PatrolNext is the vertex it walks to, PatrolBack the direction.
	Patrol     []geom.Pt
	PatrolNext int
	PatrolBack bool
	// Affix is a rare monster's variant affix drawn at spawn (P2-A10, 10
	// §6; shared with the table, read only), nil without one. AffixBasics
	// counts its committed basic attacks (NTH_BASIC_EXTRA_HIT) and
	// AuraBonus is the SAME_AFFIX_AURA bonus its provider carries now.
	Affix       *affix.Affix
	AffixBasics int
	AuraBonus   int64
}

// Returning reports a monster walking home: it takes no damage and
// gathers no threat on the way (02_requirements/10 §4).
func (e *Entity) Returning() bool { return e.Kind == Monster && e.Mob.State == MobReturn }
