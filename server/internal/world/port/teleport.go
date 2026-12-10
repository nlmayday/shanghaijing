package port

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// TeleportLister lists the destinations a transport service offers a
// character (P2-B12 他方请求②; declared here, the adapter over
// domain/transport.Lister is wired in cmd/shj-gameserver): the service's
// routes in their configured order (npc/shops route_ids, ISS-280⑤), each
// with its fee, currency, region, risk and discovery, and block_reason
// NOT_DISCOVERED or NONE (the world overlays its own state reasons). It
// reads the database, so the world calls it outside every map loop. An
// *Error is a definite failure with its code (an unknown service:
// INTERNAL); any other error is a dependency failure.
type TeleportLister interface {
	TeleportDestinations(ctx context.Context, c CharacterID, serviceID string) ([]*pb.TeleportDestination, error)
}
