package attr

import "errors"

// StatAtkAverage is the average attack. It is not a panel stat: player
// sources carry only average attack (02_requirements/05 §3.2), and a source
// on StatAtkAverage contributes the same value to ATK_MIN and ATK_MAX. It is
// also the key of the average-attack cap (§10.1).
const StatAtkAverage StatID = "ATK_AVG"

// Errors returned by aggregation.
var (
	ErrInvalidSource          = errors.New("attr: invalid source")
	ErrUnauthorisedMultiplier = errors.New("attr: independent multiplier not authorised")
	ErrNoPermanentSource      = errors.New("attr: stat has no permanent source")
	ErrInvalidParams          = errors.New("attr: invalid params")
)

// CapBasis says what a cap value is measured against.
type CapBasis uint8

// Cap bases. The zero value is invalid.
const (
	CapAbsolute      CapBasis = iota + 1 // value in the stat's storage unit
	CapAttackAnchor                      // basis points of the node's standard attack A
	CapHPAnchor                          // basis points of the node's standard HP H
	CapDefenseAnchor                     // basis points of the node's standard defense D
)

// StatCap is one row of the cap table (02_requirements/05 §10.1–§10.3;
// combat_rules.attribute_caps): permanent and combat caps of one stat.
type StatCap struct {
	Stat              StatID
	Basis             CapBasis
	Permanent         int64 // permanent-panel cap
	Combat            int64 // combat cap (permanent plus temporary)
	NoPermanentSource bool  // the permanent layer must not carry the stat
	Min               int64 // lowest effective value (e.g. crit multiplier 100%)
	Condition         ConditionTag
}

// FollowMax is the single rule for current HP and MP when the maximum
// changes (architecture rule A3; 02_requirements/05 §3.1, TC-HP-001): the
// absolute current value is kept and truncated, never scaled up.
func FollowMax(current, newMax int64) int64 {
	return max(min(current, newMax), 0)
}
