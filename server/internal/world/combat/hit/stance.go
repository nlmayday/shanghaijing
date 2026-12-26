package hit

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Stances relative to a viewer (P2-C12, 总指挥 2026-12-26; proto
// GroundAreaStance): the server computes them per viewer with this one rule
// for both visible entities (EntityAppearance.stance) and ground areas
// (GroundArea.stance). The client only uses them for default targets, fx
// dimming and hints; casts, hits and heals are still judged by Hostile and
// Friendly. The relation ignores life (Enemies, FriendlyBy under Enemies),
// so a stance does not flip while an entity lies dead. When P4's relation
// matrix (parties, attack modes, red name, guild) changes Enemies, the scene
// pushes the new stances (Scene.RelationChanged).

// Stance is how viewer sees other: an ally (itself included) FRIENDLY, an
// enemy HOSTILE, anything else NEUTRAL.
func Stance(viewer, other *entity.Entity) pb.GroundAreaStance {
	switch {
	case FriendlyBy(Enemies, viewer, other):
		return pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY
	case Enemies(viewer, other):
		return pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE
	}
	return pb.GroundAreaStance_GROUND_AREA_STANCE_NEUTRAL
}

// AreaStance is how viewer sees a ground area of owner: a heal area of an
// ally FRIENDLY, any other area of an enemy HOSTILE, else NEUTRAL (an
// ally's damage area cannot hurt the viewer, an enemy's heal cannot heal
// it).
func AreaStance(heal bool, owner, viewer *entity.Entity) pb.GroundAreaStance {
	switch {
	case heal && FriendlyBy(Enemies, owner, viewer):
		return pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY
	case !heal && Enemies(owner, viewer):
		return pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE
	}
	return pb.GroundAreaStance_GROUND_AREA_STANCE_NEUTRAL
}
