// Package transport is the region teleport (P2-B12; 02_requirements/24 §6,
// 02_requirements/09 §7, 02_requirements/15 §11; FR-TELE-001): the TELEPORT
// asset command and the destination list of a transport NPC.
//
// One TELEPORT is one asset transaction: the camp waystone check, the fee
// (econ.TeleportFee: ceil(base × r_destination); any camp back to 山海城
// takes r = 1), the wallet debit and the position transaction
// (relocdb.RelocateIn: the character's map and landing point, the arrival
// record) commit together or not at all. The landing is the route's spawn
// point on the destination map. The world checks the world state (death,
// combat, channel, handoff), the route and the NPC before submitting and
// moves the character only after the commit (P2-A15); the kernel decides
// the waystone (TELEPORT_NOT_DISCOVERED), the price (TELEPORT_PRICE_CHANGED)
// and the balance (WALLET_INSUFFICIENT). A retry with the same request_id
// is the stored result (the executor's idempotency).
//
// Free relocations (respawn, recall, region exits, GM, compensations) never
// come here: they are position transactions (relocdb) whose stored reason
// is their source (24 §6.1: 不收传送费，但记录来源).
package transport

import (
	"context"
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Routes is the bound npc/transport table with the TRANSPORT services'
// route_ids (bind.Transport).
type Routes interface {
	Route(id string) (bind.TransportRoute, bool)
	Service(serviceID string) ([]bind.TransportRoute, bool)
}

// EventTripCompleted is emitted after a teleport commits (ISS-280④,
// internal/telemetry/events.yaml).
const EventTripCompleted = "transport.trip.completed"

// Landings gives a spawn point of a map in millimetres; false when the map
// is not loaded or has no such point. The game server implements it over
// the baked maps.
type Landings interface {
	Landing(mapID, spawnID string) (x, y int32, ok bool)
}

// TestAccounts reads the account test mark (persist/accountdb), for the
// wallet entry's event.
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// Deps are the handler's collaborators.
type Deps struct {
	Routes   Routes
	Landings Landings
	Ledger   *wallet.Ledger
	Tests    TestAccounts
}

// codes are the refusals of TELEPORT.
var codes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_TELEPORT_NOT_OPEN,
	pb.ErrorCode_ERROR_CODE_TELEPORT_NOT_DISCOVERED,
	pb.ErrorCode_ERROR_CODE_TELEPORT_PRICE_CHANGED, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT,
	pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND}

// Register adds the TELEPORT handler to reg.
func Register(reg *tx.Registry, d Deps) error {
	if d.Routes == nil || d.Landings == nil || d.Ledger == nil || d.Tests == nil {
		return errors.New("transport: Register needs Routes, Landings, Ledger and Tests")
	}
	h := handler{d: d}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT, Scope: tx.ScopeCharacter,
		Locks: func(c tx.Command) ([]tx.LockKey, error) {
			return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
		},
		Events: []string{wallet.EventEntryPosted, EventTripCompleted}, Codes: codes, Run: h.run})
}

type handler struct{ d Deps }
