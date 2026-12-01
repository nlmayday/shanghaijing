package entity

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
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
// aggro and chase distances (monster_templates aggro_m, leash_m) and skill,
// and the AI's state. world/ai maintains it; a monster without a Skill has
// no AI. Empty for players and dummies.
type Mob struct {
	Aggro, Leash num.Millimetres
	Skill        build.SkillID
	State        MobState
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
}

// Returning reports a monster walking home: it takes no damage and
// gathers no threat on the way (02_requirements/10 §4).
func (e *Entity) Returning() bool { return e.Kind == Monster && e.Mob.State == MobReturn }
