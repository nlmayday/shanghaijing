package loot

// Exported RNG_LOOT draw sequence table of one death (P2-S05 contract,
// server/internal/world/loot/CONTRACT.md §2). Each value is the base of its
// asset type's range; the ranges never overlap, so skipping the soul draws
// (P2 generates no souls) leaves every other draw unchanged.
const (
	SeqStride      uint64 = seqStride   // equipment and soul draw k start at base + k×SeqStride
	SeqEquipment   uint64 = seqEquip    // equipment draws
	SeqSoul        uint64 = seqSoul     // soul draws (reserved in P2)
	SeqMaterial    uint64 = seqMaterial // material draw k is SeqMaterial + k
	SeqSpiritStone uint64 = seqStone    // the spirit stone base draw
	SeqEssence     uint64 = seqEssence  // cave essence (caves, later phases)
)
