// Package attr is the stat dictionary and stat aggregation: sources, caps,
// overflow and per-source audit (02_requirements/05 §2, §3.1, §3.2, §10).
//
// Owner: A line (docs/tasks/README.md §2). P0-S04 fixes the types and
// signatures; P0-A01 and P0-A02 implement them. B-line packages produce
// []Source (realm bare body, item equipment and sets, soul passives; forge's
// enhancement bonus enters through item.InstanceSources) and A-line code
// aggregates them. NodeAnchors is defined here rather than in realm because
// realm imports attr; realm.Anchors returns this type.
package attr

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// StatID is a formal primary stat of 02_requirements/05 §2.1.
type StatID string

// The stats of 02_requirements/05 §2.1, in document order. Storage units
// (integer, basis points, mm/s) follow that table.
const (
	StatHPMax             StatID = "HP_MAX"
	StatMPMax             StatID = "MP_MAX"
	StatAtkMin            StatID = "ATK_MIN"
	StatAtkMax            StatID = "ATK_MAX"
	StatDef               StatID = "DEF"
	StatCritChance        StatID = "CRIT_CHANCE"
	StatCritMult          StatID = "CRIT_MULT"
	StatCritResist        StatID = "CRIT_RESIST"
	StatCritDamageReduce  StatID = "CRIT_DAMAGE_REDUCE"
	StatAttackSpeed       StatID = "ATTACK_SPEED"
	StatMoveSpeed         StatID = "MOVE_SPEED"
	StatMoveSpeedBonus    StatID = "MOVE_SPEED_BONUS"
	StatCooldownReduction StatID = "COOLDOWN_REDUCTION"
	StatMPRegen           StatID = "MP_REGEN"
	StatFlatPen           StatID = "FLAT_PEN"
	StatPercentPen        StatID = "PERCENT_PEN"
	StatFlatArmorBreak    StatID = "FLAT_ARMOR_BREAK"
	StatPercentArmorBreak StatID = "PERCENT_ARMOR_BREAK"
	StatDamageBonus       StatID = "DAMAGE_BONUS"
	StatVulnerability     StatID = "VULNERABILITY"
	StatDamageReduction   StatID = "DAMAGE_REDUCTION"
	StatBlockChance       StatID = "BLOCK_CHANCE"
	StatBlockReduction    StatID = "BLOCK_REDUCTION"
	StatTenacity          StatID = "TENACITY"
	StatHealBonus         StatID = "HEAL_BONUS"
	StatHealReceived      StatID = "HEAL_RECEIVED"
	StatAntiHeal          StatID = "ANTI_HEAL"
	StatShieldBonus       StatID = "SHIELD_BONUS"
	StatPotionBonus       StatID = "POTION_BONUS"
	StatBasicLifesteal    StatID = "BASIC_LIFESTEAL"
	StatSkillLifesteal    StatID = "SKILL_LIFESTEAL"
)

// AllStats returns every stat of 02_requirements/05 §2.1 in document order.
func AllStats() []StatID {
	return []StatID{
		StatHPMax, StatMPMax, StatAtkMin, StatAtkMax, StatDef,
		StatCritChance, StatCritMult, StatCritResist, StatCritDamageReduce,
		StatAttackSpeed, StatMoveSpeed, StatMoveSpeedBonus, StatCooldownReduction,
		StatMPRegen, StatFlatPen, StatPercentPen, StatFlatArmorBreak,
		StatPercentArmorBreak, StatDamageBonus, StatVulnerability,
		StatDamageReduction, StatBlockChance, StatBlockReduction, StatTenacity,
		StatHealBonus, StatHealReceived, StatAntiHeal, StatShieldBonus,
		StatPotionBonus, StatBasicLifesteal, StatSkillLifesteal,
	}
}

// ValueKind says how a source enters the aggregation formula of
// 02_requirements/05 §3.1.
type ValueKind uint8

// Source kinds. The zero value is invalid.
const (
	KindFixed                 ValueKind = iota + 1 // added to base + fixed sum
	KindRatio                                      // added to the same-group ratio sum
	KindIndependentMultiplier                      // separate multiplier; must be authorised (§3.1)
)

// Layer separates permanent stats from combat-only stats (02_requirements/05 §10).
type Layer uint8

// Layers. The zero value is invalid.
const (
	LayerPermanent Layer = iota + 1
	LayerCombat
)

// Identifiers used by sources and panel details.
type (
	SourceID     string // stable source ID (§10.5 source_id)
	Group        string // stacking group (§10.5 group); same-group ratios add
	ConditionTag string // condition or target tag (§2.4); unmet → contributes 0
)

// Source is one contribution to one stat.
type Source struct {
	ID         SourceID
	Group      Group
	Stat       StatID
	Kind       ValueKind
	Layer      Layer
	Conditions []ConditionTag // all must hold for the source to count
	Raw        int64          // raw value in the stat's storage unit (§10.5 raw_value)
}

// SourceDetail is the per-source audit row of 02_requirements/05 §10.5.
type SourceDetail struct {
	SourceID   SourceID
	Group      Group
	Raw        int64 // raw_value
	Effective  int64 // effective_value
	Overflow   int64 // overflow
	CapVersion string
	Conditions []ConditionTag // shown in the panel (§2.4)
	Active     bool           // conditions held
	// Contribution is the source's original part of the uncapped stat in
	// the stat's unit (a ratio source's part of the accumulated base
	// included); filled only with Context.Attribute (attribution.go).
	// Share equals it: the cap cut is not spread over the sources (ISS-323
	// ruling C). Over a stat's rows the shares minus the stat's Overflow
	// plus its Adjustment add up to Effective.
	Contribution int64
	Share        int64
}

// StatValue is one stat of a panel.
type StatValue struct {
	Stat      StatID
	Effective int64
	Cap       int64 // resolved cap of the layer; meaningful when HasCap
	HasCap    bool
	Overflow  int64 // cut by the caps: uncapped minus capped (one row in the character window)
	Sources   []SourceDetail
	// PermanentCap and CombatCap are the resolved caps of both scopes
	// (§10): HasPermanentCap is false for a stat without a cap row or
	// without permanent sources; HasCombatCap is false without a cap row.
	// ATK_MIN and ATK_MAX carry the average attack's caps (§10.1).
	PermanentCap    int64
	CombatCap       int64
	HasPermanentCap bool
	HasCombatCap    bool
	// Adjustment is the effective value minus the capped sum of the
	// sources: the stat floor (§10.2 最低), the attack interval shaped from
	// its average and kept non-negative (§3.2, §10.1). It applies after
	// the caps.
	Adjustment int64
}

// Panel is an aggregated stat panel for one layer.
type Panel struct {
	Version        uint64 // set from Context.PanelVersion; settlements record it
	Layer          Layer
	FormulaVersion string
	CapVersion     string
	Stats          map[StatID]StatValue
}

// NodeAnchors are a node's standard attack, HP, defense and K
// (06_data/04 §5.1); caps and defense K read them (02_requirements/05 §9, §10).
type NodeAnchors struct {
	Node    build.Node
	Realm   build.RealmID
	Attack  int64
	HP      int64
	Defense int64
	K       int64
}

// Context is what aggregation needs besides the sources.
type Context struct {
	PanelVersion uint64         // stamped on both views of the aggregation
	Anchors      NodeAnchors    // node of the character, for caps
	Conditions   []ConditionTag // conditions that currently hold
	// Attribute also splits each stat over its sources in the panel
	// (SourceDetail.Contribution, Share; character window UI-CHAR-002).
	// Off, the aggregation allocates nothing for it.
	Attribute bool
}

// Params are the attr parameters (combat_rules.attack_spread_bps_ref,
// attribute_caps, the effect dictionary's authorised independent
// multipliers). Callers bind them from config.
type Params struct {
	FormulaVersion        string
	CapVersion            string
	AttackSpread          num.BPS
	AuthorisedMultipliers []Group
	Caps                  []StatCap
}
