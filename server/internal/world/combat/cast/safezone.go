package cast

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// ruleSelf is the target rule of a skill acting on its caster only.
const ruleSelf = "SELF"

// supportive reports a skill aimed at an ally or the caster (ALLY,
// ALLY_OR_SELF, SELF): from a safe zone it is not refused as offensive but
// by safeTarget (总指挥 2026-12-26).
func supportive(en *Entry) bool {
	r := en.Contract.TargetRule
	return AimsAlly(r) || r == ruleSelf
}

// safeTarget checks a supportive skill cast from a safe zone: its resolved
// target must stand in a safe zone too (the caster itself always does);
// otherwise SKILL_TARGET_NOT_IN_SAFE_ZONE. Casts from outside are not
// limited, nor other skills (offensive ones were refused before).
func safeTarget(w World, e *entity.Entity, en *Entry, tgt entity.ID, inSafe bool) pb.ErrorCode {
	if !inSafe || !supportive(en) || tgt == 0 || tgt == e.ID {
		return 0
	}
	if t, ok := w.Entity(tgt); ok && w.InSafeZone(t.Move.Pos()) {
		return 0
	}
	return pb.ErrorCode_ERROR_CODE_SKILL_TARGET_NOT_IN_SAFE_ZONE
}
