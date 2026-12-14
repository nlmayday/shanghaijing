package port

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// GearPiece is one equipment instance as the attribute providers read it:
// its equip slot (empty for a piece not worn), its instance ID and its
// stored generation input (docs/architecture/combat-and-items.md rule I1:
// attributes are derived by rules/item, never stored).
type GearPiece struct {
	EquipSlot  string
	InstanceID string
	Input      build.EquipmentInstance
}

// Gear is a character's worn pieces at a version: the equipped container's
// version, which every committed equip change raises (rule I2 装配版本号).
// A map loop applies a Gear only when it is newer than the one it holds, so
// the same version delivered twice adds nothing.
type Gear struct {
	Version uint64
	Pieces  []GearPiece
}

// Equipment reads a character's equipment from the database (P2-B07;
// declared here, the adapter over persist/itemdb is wired in
// cmd/shj-gameserver). The world calls it outside every map loop: when a
// character enters the world and after its committed equip or unequip.
// An *Error is a definite failure with its code; any other error is a
// dependency failure.
type Equipment interface {
	// Gear reads the worn pieces and the equipped container's version.
	Gear(ctx context.Context, c CharacterID) (Gear, error)
	// Piece reads one equipment instance the character owns (bag,
	// equipped or warehouse) for an item comparison; another character's
	// or a missing piece is an *Error with ASSET_NOT_FOUND, a stack one
	// with EQUIP_SLOT_MISMATCH.
	Piece(ctx context.Context, c CharacterID, itemID string) (GearPiece, error)
}

// NoEquipment is the Equipment of a world without the B line's reader:
// nobody wears anything and a comparison is UNAVAILABLE.
type NoEquipment struct{}

var _ Equipment = NoEquipment{}

// Gear implements Equipment.
func (NoEquipment) Gear(context.Context, CharacterID) (Gear, error) { return Gear{}, nil }

// Piece implements Equipment.
func (NoEquipment) Piece(context.Context, CharacterID, string) (GearPiece, error) {
	return GearPiece{}, Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "equipment: no reader wired")
}
