package port

import (
	"errors"
	"fmt"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func TestCodeOf(t *testing.T) {
	coded := Errorf(pb.ErrorCode_ERROR_CODE_WORLD_BUSY, "queue %d full", 3)
	cases := []struct {
		name string
		err  error
		want pb.ErrorCode
	}{
		{"nil", nil, pb.ErrorCode_ERROR_CODE_UNSPECIFIED},
		{"coded", coded, pb.ErrorCode_ERROR_CODE_WORLD_BUSY},
		{"wrapped", fmt.Errorf("deliver: %w", coded), pb.ErrorCode_ERROR_CODE_WORLD_BUSY},
		{"plain", errors.New("boom"), pb.ErrorCode_ERROR_CODE_INTERNAL},
	}
	for _, tc := range cases {
		if got := CodeOf(tc.err); got != tc.want {
			t.Errorf("%s: CodeOf=%v, want %v", tc.name, got, tc.want)
		}
	}
	if got := coded.Error(); got != "world: ERROR_CODE_WORLD_BUSY: queue 3 full" {
		t.Errorf("Error()=%q", got)
	}
}
