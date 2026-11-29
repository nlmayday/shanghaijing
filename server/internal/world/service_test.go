package world

import (
	"context"
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Until P1-A01/A16 land, every entry point reports ErrUnsupported instead of
// pretending to succeed.
func TestServiceStubsReportUnsupported(t *testing.T) {
	s := NewService(Deps{})
	ctx := context.Background()
	_, joinErr := s.Join(ctx, port.JoinRequest{})
	_, leaveErr := s.Leave(ctx, 1, "c", port.LeaveLogout)
	_, forceErr := s.ForceLeave(ctx, 1, port.LeaveTakeover)
	_, gmErr := s.Teleport(ctx, port.GMCaller{}, nil)
	_, openErr := s.OpenRange(ctx, port.GMCaller{}, nil)
	_, closeErr := s.CloseRange(ctx, port.GMCaller{}, nil)
	for name, err := range map[string]error{
		"Deliver": s.Deliver(port.Command{}), "Join": joinErr, "Leave": leaveErr,
		"ForceLeave": forceErr, "Teleport": gmErr, "OpenRange": openErr, "CloseRange": closeErr,
	} {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: err=%v, want ErrUnsupported", name, err)
		}
	}
}
