package build

// Machine codes fixed by DEC-2026-059. Chinese names live only in display
// keys. Values are spelled exactly as stored in config and instances.

// Instance source types (source_type; equipment and souls).
const (
	SourceDrop         SourceType = "DROP"
	SourceCraft        SourceType = "CRAFT"
	SourceFuse         SourceType = "FUSE"
	SourceQuest        SourceType = "QUEST"
	SourceShop         SourceType = "SHOP"
	SourceActivity     SourceType = "ACTIVITY"
	SourceCompensation SourceType = "COMPENSATION"
	SourceMigration    SourceType = "MIGRATION"
	SourceTest         SourceType = "TEST"
)

// AllSourceTypes lists every source type.
func AllSourceTypes() []SourceType {
	return []SourceType{SourceDrop, SourceCraft, SourceFuse, SourceQuest, SourceShop,
		SourceActivity, SourceCompensation, SourceMigration, SourceTest}
}

// SoulCategory is a soul's source category (source_category, 08 §3).
type SoulCategory string

const (
	SoulCategoryNatal  SoulCategory = "NATAL"
	SoulCategoryWild   SoulCategory = "WILD"
	SoulCategoryGuild  SoulCategory = "GUILD"
	SoulCategoryRanger SoulCategory = "RANGER"
	SoulCategoryFused  SoulCategory = "FUSED"
)

// AllSoulCategories lists every soul source category.
func AllSoulCategories() []SoulCategory {
	return []SoulCategory{SoulCategoryNatal, SoulCategoryWild, SoulCategoryGuild,
		SoulCategoryRanger, SoulCategoryFused}
}

// SoulSlot is a soul slot code (equipped_slot). SoulInstance.EquippedSlot
// stays a plain string holding one of these values or "" (not equipped).
type SoulSlot string

const (
	SoulSlotNatal SoulSlot = "NATAL"
	SoulSlotBuild SoulSlot = "BUILD"
)

// AllSoulSlots lists every soul slot.
func AllSoulSlots() []SoulSlot { return []SoulSlot{SoulSlotNatal, SoulSlotBuild} }
