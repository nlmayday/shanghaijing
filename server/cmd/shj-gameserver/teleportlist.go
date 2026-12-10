package main

import (
	"context"
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/domain/transport"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// destinationLister is domain/transport.Lister.
type destinationLister interface {
	Destinations(ctx context.Context, character int64, serviceID string) ([]*pb.TeleportDestination, error)
}

// teleportLister adapts the B line's destination list to the world's
// port.TeleportLister (P2-B12 他方请求②). The world asks only with the
// TRANSPORT services of its own NPCs, so an unknown service is a
// configuration mismatch: a definite INTERNAL failure. Other errors (the
// database) stay plain.
type teleportLister struct {
	lister destinationLister
}

var _ port.TeleportLister = teleportLister{}

// TeleportDestinations implements port.TeleportLister.
func (l teleportLister) TeleportDestinations(ctx context.Context, c port.CharacterID, serviceID string) ([]*pb.TeleportDestination, error) {
	list, err := l.lister.Destinations(ctx, int64(c), serviceID)
	if errors.Is(err, transport.ErrUnknownService) {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "teleport destinations: %v", err)
	}
	return list, err
}
