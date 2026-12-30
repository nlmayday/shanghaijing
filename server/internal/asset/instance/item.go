package instance

import (
	"encoding/json"
	"time"
)

// Kind is items.kind: an equipment instance (always one piece, with a row
// in equipment_instances) or a stack batch.
type Kind string

// Kinds.
const (
	KindEquipment Kind = "EQUIPMENT"
	KindStack     Kind = "STACK"
)

// Binding is items.binding (15 §7).
type Binding string

// Bindings.
const (
	Unbound          Binding = "UNBOUND"
	BoundToCharacter Binding = "CHARACTER"
	BoundToAccount   Binding = "ACCOUNT"
)

// NoSlot marks a place without a grid slot (equipped, ground, escrow,
// terminal).
const NoSlot = -1

// Place is where an instance is and who owns it: exactly one location,
// with the container slot or the reference that location needs, and at
// most one owner (05_technology/02 §3 invariant 1; persist README §8.6).
type Place struct {
	Location      Location
	ContainerID   int64  // container locations only
	ContainerKind string // containers.kind of ContainerID
	Slot          int    // grid slot, NoSlot when none
	EquipSlot     string // equipped only: the equip slot ID
	RefID         int64  // ground drop, buyback entry, claim, escrow order or case
	OwnerChar     int64
	OwnerAccount  int64
}

// InSlot is a grid slot of a character container (bag, quest bag,
// character warehouse).
func InSlot(loc Location, containerID int64, containerKind string, slot int, ownerChar int64) Place {
	return Place{Location: loc, ContainerID: containerID, ContainerKind: containerKind, Slot: slot, OwnerChar: ownerChar}
}

// InAccountWarehouse is a slot of the account warehouse.
func InAccountWarehouse(containerID int64, slot int, ownerAccount int64) Place {
	return Place{Location: LocAccountWarehouse, ContainerID: containerID, ContainerKind: string(LocAccountWarehouse),
		Slot: slot, OwnerAccount: ownerAccount}
}

// Equipped is an equip slot of the character's equipped container.
func Equipped(containerID int64, equipSlot string, ownerChar int64) Place {
	return Place{Location: LocEquipped, ContainerID: containerID, ContainerKind: string(LocEquipped), Slot: NoSlot,
		EquipSlot: equipSlot, OwnerChar: ownerChar}
}

// AtRef is a ground or escrow location named by its reference (drop ID,
// buyback entry ID, pending claim ID, order ID, case ID).
func AtRef(loc Location, refID, ownerChar int64) Place {
	return Place{Location: loc, Slot: NoSlot, RefID: refID, OwnerChar: ownerChar}
}

// Source is where an instance came from (06_data/03 §2 source_class and
// ItemInstanceView 14–18). It never changes after creation.
type Source struct {
	Class             string // source_class: NATURAL … TEST
	EventID           string
	MapID             string
	Region            string
	MonsterTemplateID string
}

// Item is one row of items.
type Item struct {
	ID             int64
	Kind           Kind
	TemplateID     string
	Amount         int64
	Binding        Binding
	BoundOwnerID   int64 // character or account ID; 0 when unbound
	Source         Source
	RootEventID    string // generating root event (§3 invariant 6)
	ReplacesItemID int64  // a replacement points to the original; 0 when none
	Place          Place
	Locked         bool
	ExpiresAt      time.Time // absolute expiry; zero when the item never expires
	// AcquiredAt is when the instance entered its owner's holding
	// (AcquiredAfter); zero when unknown or never held (P2-S07i).
	AcquiredAt time.Time
	// TestMark is items.test_marked as stored (ISS-407): set when the
	// instance was created for, or moved to, a test account, or dropped by a
	// test account's kill. Once set it is never cleared.
	TestMark bool
	Version  int64
}

// TestMarked is the instance's test mark (items.test_marked): the stored
// mark, or a GM or TEST source, which is always marked.
func (it Item) TestMarked() bool {
	return it.TestMark || it.Source.Class == "GM" || it.Source.Class == "TEST"
}

// Affix is one rolled affix of an equipment instance (07 §15.1).
type Affix struct {
	AffixID string `json:"affix_id"`
	Tier    int    `json:"tier"`
	Value   int64  `json:"value"`
}

// EnhanceBatch is one enhancement input batch (07 §12, §15.1).
type EnhanceBatch struct {
	MaterialID  string `json:"material_id"`
	Qty         int64  `json:"qty"`
	Bound       bool   `json:"bound"`
	SpiritStone int64  `json:"spirit_stone"`
}

// Equipment is the generation input of an equipment instance, one row of
// equipment_instances (07 §15.1). Computed attributes are never stored
// (docs/architecture/combat-and-items.md rule I1).
type Equipment struct {
	ItemLevel              int
	Node                   int
	SlotID                 string
	QualityID              string
	AptitudeBandID         string
	AptitudeMicro          int64 // aptitude multiplier, parts per million
	Affixes                []Affix
	BaseShare              int64
	SetID                  string
	UniqueID               string
	EnhanceLevel           int
	EnhanceBatches         []EnhanceBatch
	EnhanceSurplus         int64
	ReforgeSlot            *int
	ReforgeCount           int
	ReforgePending         json.RawMessage
	ProgressionEntitlement bool
	OriginalOwnerID        int64
	Lineage                []int64 // the three input instance IDs of a crafted item
	VeinTaxRightRef        int64
	RuleVersion            string
	SeedBranch             string
}
