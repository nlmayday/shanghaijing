package transport

import (
	"context"
	"errors"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
)

// Lister builds the destination list of a transport NPC
// (TeleportDestinationsRequest → TeleportDestinationsView, payload 1105;
// 24 §6.2, 15 §11). The world answers the request: it checks the NPC
// (entity, distance) and knows the NPC's TRANSPORT service, then asks for
// that service's routes (npc/shops route_ids, in their order; ISS-280⑤).
// The fee, currency, region, risk and discovery are the
// server's; block_reason here is NOT_DISCOVERED or NONE, and the world
// overlays the world-state reasons of 24 §6.2 (combat first, by the
// proto's order) on the discovered ones.
type Lister struct {
	routes Routes
	q      landmarkdb.Querier
}

// NewLister reads discoveries through q (the connection pool).
func NewLister(routes Routes, q landmarkdb.Querier) *Lister { return &Lister{routes: routes, q: q} }

// ErrUnknownService: the service ID is no TRANSPORT row of npc/shops.
var ErrUnknownService = errors.New("transport: not a TRANSPORT service")

// Destinations lists the routes a TRANSPORT service offers the character,
// in the service's route_ids order. Undiscovered routes are listed too,
// marked; whether to show them is the client's choice (ISS-281).
func (l *Lister) Destinations(ctx context.Context, character int64, serviceID string) ([]*pb.TeleportDestination, error) {
	routes, ok := l.routes.Service(serviceID)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownService, serviceID)
	}
	found, err := landmarkdb.Activated(ctx, l.q, character)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.TeleportDestination, 0, len(routes))
	for _, r := range routes {
		fee, err := Fee(r)
		if err != nil {
			return nil, fmt.Errorf("transport: route %s: %w", r.ID, err)
		}
		d := &pb.TeleportDestination{DestinationId: r.ID, NameKey: r.NameKey, RegionId: r.Region, Cost: fee,
			CurrencyId: r.Currency, RiskId: r.Risk, Discovered: !r.DiscoveryRequired || found[r.Landmark],
			BlockReason: pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NONE}
		switch {
		case !r.Open: // not open first: it holds whoever asks (DEC-173)
			d.BlockReason = pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_OPEN
		case !d.Discovered:
			d.BlockReason = pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_DISCOVERED
		}
		out = append(out, d)
	}
	return out, nil
}
