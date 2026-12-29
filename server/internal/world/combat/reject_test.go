package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

func TestRejectCode(t *testing.T) {
	cases := map[api.RejectReason]string{
		api.RejectInvalidTarget:        "ERROR_CODE_SKILL_INVALID_TARGET",
		api.RejectInsufficientResource: "ERROR_CODE_SKILL_INSUFFICIENT_RESOURCE",
		api.RejectOutOfRange:           "ERROR_CODE_SKILL_OUT_OF_RANGE",
		api.RejectConditionUnmet:       "ERROR_CODE_SKILL_CONDITION_UNMET",   // DEC-2026-110
		api.RejectTargetNotMarked:      "ERROR_CODE_SKILL_TARGET_NOT_MARKED", // ISS-374
		"NO_SUCH_REASON":               "ERROR_CODE_INTERNAL",
	}
	for reason, want := range cases {
		if got := RejectCode(reason).String(); got != want {
			t.Errorf("RejectCode(%s) = %s, want %s", reason, got, want)
		}
	}
}
