// Package lootplan holds the kill settlement contract's value types (P2-S05,
// server/internal/world/loot/CONTRACT.md): the plan the world builds for one
// monster death, and the request and result types of the three asset
// transactions behind it (settle, pick up, expire).
//
// It lives under asset, not world, because both sides use it: the world
// (A12a, A13) builds plans and requests, and the asset kernel's handlers
// (B06, asset/loot) commit them. World may import asset; asset and domain
// must never import world (AGENTS.md §5). The package has no IO and no
// state: only types, the death event ID format and structural validation.
// The world-side interfaces that carry these values are declared in
// world/port (loot.go), where their user is.
package lootplan

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// Errors returned by Validate and ParseDeathEventID.
var (
	ErrInvalidPlan = errors.New("lootplan: invalid plan")
	// ErrSoulReserved: a soul drop in a plan. The soul draw range is
	// reserved but P2 generates no soul instances (CONTRACT.md §2).
	ErrSoulReserved = errors.New("lootplan: soul drops are reserved")
	ErrDeathEventID = errors.New("lootplan: invalid death event ID")
)

// DeathEventID identifies one monster death (CONTRACT.md §1). The map loop
// takes it from platform/id at the death tick; it seeds RNG_LOOT and is the
// settlement's idempotency key. Valid IDs are > 0 and fit a bigint.
type DeathEventID uint64

// String is the decimal form stored in kill_settlements.death_event_id.
func (d DeathEventID) String() string { return strconv.FormatUint(uint64(d), 10) }

// RootEvent is the generating root event of every instance the death
// creates: "drop:<decimal>" (ISS-231 format).
func (d DeathEventID) RootEvent() string { return "drop:" + d.String() }

// ParseDeathEventID parses the canonical decimal form: no sign, no leading
// zero, no spaces, 1 ≤ value ≤ MaxInt64.
func ParseDeathEventID(s string) (DeathEventID, error) {
	if s == "" || s[0] < '1' || s[0] > '9' {
		return 0, fmt.Errorf("%w: %q", ErrDeathEventID, s)
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("%w: %q", ErrDeathEventID, s)
	}
	return DeathEventID(v), nil
}

// CurrentSeedVersion is kill_settlements.seed_version for plans drawn with
// the current platform/rng algorithm.
func CurrentSeedVersion() string {
	return fmt.Sprintf("%s/%d", rng.Algorithm, rng.AlgorithmVersion)
}

// RollKind is the asset type of a draw (kill_loot_audit.roll_kind).
type RollKind string

// Roll kinds. Essence has a sequence range but no audit kind yet (caves come
// later); P2 plans may not carry it.
const (
	RollEquipment   RollKind = "EQUIPMENT"
	RollSoul        RollKind = "SOUL"
	RollMaterial    RollKind = "MATERIAL"
	RollSpiritStone RollKind = "SPIRIT_STONE"
	RollEssence     RollKind = "ESSENCE"
)

// The draw sequence table (CONTRACT.md §2), the formula library's values.
const (
	SeqStride      = loot.SeqStride
	SeqEquipment   = loot.SeqEquipment
	SeqSoul        = loot.SeqSoul
	SeqMaterial    = loot.SeqMaterial
	SeqSpiritStone = loot.SeqSpiritStone
	SeqEssence     = loot.SeqEssence
	seqEnd         = SeqEssence + (SeqEssence - SeqSpiritStone)
)

// KindOfSeq names the range a draw sequence number falls in.
func KindOfSeq(seq uint64) (RollKind, bool) {
	switch {
	case seq < SeqEquipment || seq >= seqEnd:
		return "", false
	case seq < SeqSoul:
		return RollEquipment, true
	case seq < SeqMaterial:
		return RollSoul, true
	case seq < SeqSpiritStone:
		return RollMaterial, true
	case seq < SeqEssence:
		return RollSpiritStone, true
	default:
		return RollEssence, true
	}
}
