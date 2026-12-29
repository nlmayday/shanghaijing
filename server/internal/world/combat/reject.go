// Package combat is the world's combat kernel (A line; P1-A09–A11, A17).
// P1-S06 fixes how behaviour rejections reach the client.
package combat

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// RejectCode maps a behaviour's api.RejectReason to the SKILL_* error code
// sent to the client. Unknown reasons are kernel bugs and report INTERNAL.
func RejectCode(r api.RejectReason) pb.ErrorCode {
	switch r {
	case api.RejectInvalidTarget:
		return pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET
	case api.RejectInsufficientResource:
		return pb.ErrorCode_ERROR_CODE_SKILL_INSUFFICIENT_RESOURCE
	case api.RejectOutOfRange:
		return pb.ErrorCode_ERROR_CODE_SKILL_OUT_OF_RANGE
	case api.RejectConditionUnmet:
		return pb.ErrorCode_ERROR_CODE_SKILL_CONDITION_UNMET // DEC-2026-110
	case api.RejectTargetNotMarked:
		return pb.ErrorCode_ERROR_CODE_SKILL_TARGET_NOT_MARKED // ISS-374
	}
	return pb.ErrorCode_ERROR_CODE_INTERNAL
}
