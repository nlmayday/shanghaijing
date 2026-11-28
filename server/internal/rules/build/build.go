// Package build is the shared, types-only vocabulary of the formula library:
// identifiers, the equipment and soul instance records, the loadout and the
// six-metric vector (P0-S04).
//
// Owner: coordinator (docs/tasks/README.md §2); changed only in contract
// tasks. It is a base package: it imports only the standard library,
// platform and other base packages, so every formula package can use it
// without cycles. Band judgement lives in rules/item/band (B line); metric
// computation lives in the A-line timeline kernel.
//
// Configuration IDs are typed strings holding the config row id
// (data/README.md §4); values never appear in code.
package build

import (
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Node is a growth node, realm_nodes.node_id (06_data/04 §5.1).
type Node int

// Configuration identifiers (06_data/04 §5–§7).
type (
	RealmID    string // realm_nodes.realm_id
	ClassID    string // classes.class_id (sect)
	ManualID   string // classes.manual_ids element
	SkillID    string // skills.skill_id
	SlotID     string // equipment_templates.slot_id
	Grade      string // item/qualities id; souls use the same five grades (02_requirements/08 §5)
	TemplateID string // equipment_templates.template_id
	SetID      string // set template set_id
	UniqueID   string // unique template unique_id
	AffixID    string // affixes.affix_id
	MaterialID string // material id (enhance_batches.material_id)
	SpeciesID  string // soul_species id
	PassiveID  string // soul passive ID (02_requirements/08 §8)
	MutationID string // soul mutation ID (02_requirements/08 §9.2)
	SourceType string // instance source_type (02_requirements/07 §15.1, 08 §3)
)

// SourceClass is the event envelope source_class (06_data/03 §2).
type SourceClass string

// The source_class values of 06_data/03 §2.
const (
	SourceClassNatural      SourceClass = "NATURAL"
	SourceClassAuto         SourceClass = "AUTO"
	SourceClassQuest        SourceClass = "QUEST"
	SourceClassCraft        SourceClass = "CRAFT"
	SourceClassStore        SourceClass = "STORE"
	SourceClassActivity     SourceClass = "ACTIVITY"
	SourceClassSocial       SourceClass = "SOCIAL"
	SourceClassPayment      SourceClass = "PAYMENT"
	SourceClassGM           SourceClass = "GM"
	SourceClassCompensation SourceClass = "COMPENSATION"
	SourceClassMigration    SourceClass = "MIGRATION"
	SourceClassTest         SourceClass = "TEST"
)

// SourceInfo describes where a generated instance comes from. GM and TEST
// classes mark test assets (AGENTS.md §4).
type SourceInfo struct {
	Type         SourceType  // source_type
	Class        SourceClass // source_class
	Region       string      // source_region
	Event        id.ID       // source_event: death event, craft request, quest, ...
	Owner        id.ID       // original_owner
	Lineage      []id.ID     // input instance IDs (craft, fusion)
	Binding      bool        // the source forces binding
	VeinTaxRight bool        // vein tax right granted (DEC-2026-022)
}

// Affix is one affix entry {affix_id, tier, value} (02_requirements/07 §15.1).
type Affix struct {
	AffixID AffixID
	Tier    int
	Value   int64 // in the stat's storage unit (02_requirements/05 §2.1)
}

// EnhanceBatch is one enhance input batch (02_requirements/07 §15.1, §12).
type EnhanceBatch struct {
	MaterialID  MaterialID
	Qty         int64
	Bound       bool
	SpiritStone int64
}

// EquipmentInstance carries every field of 02_requirements/07 §15.1.
// Formula functions leave InstanceID, owners and CreatedAt for the caller.
type EquipmentInstance struct {
	InstanceID             id.ID
	TemplateID             TemplateID
	ItemLevel              int
	Node                   Node
	Slot                   SlotID
	Grade                  Grade
	Aptitude               num.BPS // 10000 = 1.00 (aptitude_bands min/max_bps)
	Affixes                []Affix
	BaseShare              num.BPS // base_share, basis points (DEC-2026-053)
	SetID                  SetID
	UniqueID               UniqueID
	EnhanceLevel           int
	EnhanceBatches         []EnhanceBatch
	EnhanceSurplus         int64 // enhance_surplus, in base-equivalent material units
	ReforgeSlot            int   // locked affix position, 1-based; 0 = none
	ReforgeCount           int
	ReforgePending         []Affix // pending reforge result; nil = none
	Binding                bool
	ProgressionEntitlement string // progression_entitlement (tutorial gear); empty = none
	SourceType             SourceType
	SourceRegion           string
	SourceEvent            id.ID
	OriginalOwner          id.ID
	CurrentOwner           id.ID
	CreatedAt              time.Time
	Lineage                []id.ID
	VeinTaxRightRef        id.ID // vein_tax_right record; 0 = none
	Locked                 bool
	RuleVersion            string
	SeedBranch             []contract.RollStep
	Version                int64
}

// SoulInstance carries every field of 02_requirements/08 §3.
type SoulInstance struct {
	InstanceID     id.ID
	SpeciesID      SpeciesID
	ActiveSkillID  SkillID
	Grade          Grade
	Aptitude       num.BPS // 10000 = 1.00
	PassiveAffix   PassiveID
	MutationID     MutationID // empty = none
	Compatibility  int
	Binding        bool
	SoulRealm      RealmID
	SourceType     SourceType
	SourceRegion   string
	SourceEvent    id.ID
	OriginalOwner  id.ID
	CurrentOwner   id.ID
	CreatedAt      time.Time
	Lineage        []id.ID
	TaxState       string
	WashCount      int
	EquippedSlot   string       // "" = not equipped; otherwise a SoulSlot code (DEC-2026-059)
	SourceCategory SoulCategory // source_category (DEC-2026-052, 059)
	ActiveEnabled  bool
	Version        int64
}

// Loadout is one character build (P0-S04).
type Loadout struct {
	Node      Node
	Class     ClassID
	Manual    ManualID
	Equipment []EquipmentInstance
	Souls     []SoulInstance
	SkillBar  []SkillID
}

// Band is a build band (02_requirements/23 §3).
type Band string

// The four bands.
const (
	BandG0 Band = "G0"
	BandG1 Band = "G1"
	BandG2 Band = "G2"
	BandG3 Band = "G3"
)

// AllBands returns G0–G3 in order.
func AllBands() []Band { return []Band{BandG0, BandG1, BandG2, BandG3} }

// Metric names one indicator of 02_requirements/23 §4.1.
type Metric string

// The six indicators.
const (
	MetricDPS60      Metric = "DPS_60"
	MetricBurst3     Metric = "Burst_3"
	MetricEHP        Metric = "EHP"
	MetricRecovery5  Metric = "Recovery_5"
	MetricControl60  Metric = "Control_60"
	MetricMobility60 Metric = "Mobility_60"
)

// AllMetrics returns the six indicators in document order.
func AllMetrics() []Metric {
	return []Metric{MetricDPS60, MetricBurst3, MetricEHP, MetricRecovery5, MetricControl60, MetricMobility60}
}

// MetricSet holds the six indicators for one scene (02_requirements/23 §4.1).
type MetricSet struct {
	DPS60      float64         // effective damage per second over the 60 s timeline
	Burst3     int64           // max effective damage in any 3 s window
	EHP        int64           // HP × (K + effective DEF) / K
	Recovery5  int64           // max effective heal + lifesteal + new shield in any 5 s window
	Control60  num.Millis      // effective hard control on a standard-tenacity target in 60 s
	Mobility60 num.Millimetres // legal skill displacement plus converted move-speed gain in 60 s
}

// MetricVector reports every indicator for PVE and PVP (02_requirements/23 §4.1).
type MetricVector struct {
	PVE MetricSet
	PVP MetricSet
}
