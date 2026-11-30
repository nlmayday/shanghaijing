package entity

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// LifeState is an entity's place in the death state machine, named as in
// 05_technology/02 §11 (P1-A15). The zero value is ALIVE.
type LifeState uint8

// Life states (LifeState in world_combat.proto).
const (
	LifeAlive LifeState = iota
	LifeDyingLocked
	LifeDeathComputed
	LifeDeathCommitted
	LifeRespawnable
	LifeDeathCommitFailed
	LifeDeathReviewHold
	LifeDeathVoided
)

// Death is what an entity's latest death recorded (P1-A15): when, the
// last hit's source and root event, when a respawn may be requested and
// the display name key of the respawn point it would go to.
type Death struct {
	At            num.Millis
	Killer        ID
	Root          uint64
	RespawnableAt num.Millis
	PointKey      string
}
