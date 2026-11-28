package realm

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// NodeRow is one realm_nodes row (06_data/04 §5.1).
type NodeRow struct {
	Node                build.Node
	Realm               build.RealmID
	Stage               int   // stage_index, 1..NodesPerRealm
	CultivationRequired int64 // cultivation to advance to the next node; 0 on the last node
	Attack              int64 // base_attack (average attack anchor)
	HP                  int64 // base_hp
	Defense             int64 // base_defense
	K                   int64
}

// RealmRow is one realms row (06_data/04 §5.6). The economy multiplier
// r = sqrt(A_realm_first / A_first) is stored exactly as its radicand.
type RealmRow struct {
	Realm                 build.RealmID
	Order                 int // realm_order, 1..5
	Radicand              num.RealmRadicand
	StdCultivationPerHour int64
	NormalKillCultivation int64
}

// ClassBase is one base_stats row (06_data/04 §5.7).
type ClassBase struct {
	Class          build.ClassID
	HPRatio        num.RatioFP
	AttackRatio    num.RatioFP
	DefenseRatio   num.RatioFP
	BaseMP         int64
	MoveSpeedRatio num.RatioFP
}

// BareShare is the share of the standard anchor carried by the bare body
// (bare_*_share_bps_ref, 06_data/04 §5.7).
type BareShare struct {
	Attack  num.BPS
	HP      num.BPS
	Defense num.BPS
}

// Params are the realm parameters bound from realm_nodes, realms and
// base_stats. Later tasks (P0-B02) add the cultivation parameters.
type Params struct {
	FormulaVersion string
	Nodes          []NodeRow // ordered by node, starting at node 1
	Realms         []RealmRow
	NodesPerRealm  int // nodes per major realm; anchors double once per realm
	Classes        []ClassBase
	BareShare      BareShare
	BaseMoveSpeed  int64        // base_move_speed_mm_s
	BareRounding   num.Rounding // rounding of anchor × share × class ratio (ISS-064)

	Cultivation CultivationParams
}
