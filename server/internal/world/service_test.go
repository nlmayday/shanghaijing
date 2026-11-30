package world

import (
	"context"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// A service without a runtime runs no map: joins are refused with a code
// instead of pretending to succeed.
func TestServiceWithoutRuntimeRunsNoMap(t *testing.T) {
	s, err := NewService(Deps{Store: newMemStore()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Join(context.Background(), port.JoinRequest{Character: 1}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE {
		t.Fatalf("join: %v", err)
	}
	if _, err := s.Leave(context.Background(), 1, "c", port.LeaveLogout); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Fatalf("leave: %v", err)
	}
}
