package item

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// AnchorAxis names the node anchor an affix value is a percentage of.
type AnchorAxis string

// Anchor axes; AxisNone marks affixes whose tier values are absolute.
const (
	AxisNone    AnchorAxis = ""
	AxisAttack  AnchorAxis = "attack"
	AxisHP      AnchorAxis = "hp"
	AxisDefense AnchorAxis = "defense"
)

// AffixRow is one affixes row (06_data/04 §6.3).
type AffixRow struct {
	Affix     build.AffixID
	Stat      attr.StatID
	Condition attr.ConditionTag // empty = unconditional
	Axis      AnchorAxis        // tier values are basis points of this anchor; AxisNone = absolute
	Tiers     []int64           // tier_values T1..Tn
	CostCoef  num.RatioFP
	Slots     []build.SlotID // eligible_slots
	Special   bool           // special passive (02_requirements/07 §8); never in a roll pool
}

// AptitudeBand is one aptitude_bands row; the last band's maximum is closed.
type AptitudeBand struct {
	Band string
	Min  num.BPS
	Max  num.BPS
}

// ExclusionRow is one exclusions row (06_data/04 §6.3): at most Max members
// per item, except in CoexistOnly slots where the limit does not apply.
type ExclusionRow struct {
	Group          string
	Max            int
	Members        []build.AffixID
	CoexistOnly    []build.SlotID
	ConflictGroups []string // effect cooldown groups members may not sit next to
}

// RollTable is affix_roll_tables for one rule version (AFFIX-ROLL-V1).
// Pools are the legal family pools per slot in draw order; an affix
// appended to the library joins generation only through a new pool version.
type RollTable struct {
	Version string
	Count   map[build.Grade][]uint64 // count_weights, index = affix count
	Tier    map[build.Grade][]uint64 // tier_weights, index 0 = T1
	Pools   map[build.SlotID][]build.AffixID
}
